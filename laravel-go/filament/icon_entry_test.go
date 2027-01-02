package filament_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/filamentphp/filament-laravel-go"
	"github.com/filamentphp/filament-laravel-go/actions"
	"github.com/filamentphp/filament-laravel-go/forms"
	"github.com/filamentphp/filament-laravel-go/infolists"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

func TestIconEntriesInferBooleansFromDeclaredColumnsNotValues(t *testing.T) {
	type member struct {
		Name   string
		Active bool `db:"is_active"`
		Status *bool
	}
	status := infolists.NewIconEntryFromAttribute(invoiceStatus).State(func(ctx *filament.Context) (any, error) {
		record, err := ctx.Subject[member]()
		if err != nil {
			return nil, err
		}

		return record.Status, nil
	})
	client := newPage(t,
		infolists.NewRepeatableEntry("members").State([]member{{Status: new(false)}, {}}).Schema([]filament.Component{
			infolists.NewIconEntry("is_active").State(false),
			status,
			infolists.NewIconEntry("is_active").State(false).Boolean(false),
			infolists.NewIconEntry("name").State(false),
		}),
		infolists.NewIconEntry("is_active").Subject(filament.NewMapSubject(map[string]any{"is_active": false})),
	)
	const first = "page.schema.0.schema.0.schema."
	client.Get(editPage).AssertOK().
		AssertProp(first+"0.props.boolean", true).
		AssertProp(first+"1.props.label", "Payment status").
		AssertProp(first+"1.props.state", false).
		AssertProp(first+"1.props.boolean", true).
		AssertProp(first+"2.props.boolean", false).
		AssertProp(first+"3.props.boolean", false).
		AssertProp("page.schema.0.schema.1.schema.1.props.state", nil).
		AssertProp("page.schema.0.schema.1.schema.1.props.boolean", true).
		AssertProp("page.schema.1.props.state", false).
		AssertProp("page.schema.1.props.boolean", false)
}

func TestIconEntriesUseTheRelatedFieldTypeEvenWithoutAnInstance(t *testing.T) {
	type author struct {
		Admin  *bool `db:"is_admin"`
		Active string
	}
	type post struct {
		Author *author `model:"belongs_to"`
		Active bool
	}
	client := newClient(t, filament.NewPanel("admin").GuestAccess().Pages(filament.NewPage("edit").Content(filament.NewSchema(
		infolists.NewIconEntry("author.is_admin").State(false),
		infolists.NewIconEntryFromAttribute(inferredAttribute("author.is_admin")).Boolean(false),
		infolists.NewIconEntry("author.active").State(true),
		infolists.NewIconEntry("author.active").State(true).Boolean(true),
	).Subject(filament.NewSubject[post]()))))
	client.Get(editPage).AssertOK().
		AssertProp("page.schema.0.props.boolean", true).
		AssertProp("page.schema.1.props.boolean", false).
		AssertProp("page.schema.2.props.boolean", false).
		AssertProp("page.schema.3.props.boolean", true)
}

func TestIconEntriesInferOnlyReadableRelatedBooleansInAView(t *testing.T) {
	posts := filament.NewResource[choicePost]().Slug("posts").Actions(actions.NewViewAction()).RecordTitleAttribute("title").
		Relationships(filament.NewRelationship[choiceUser]("author")).
		Attributes([]filament.ResourceAttribute{filament.NewAttribute("author.allowed")}).
		Infolist(filament.NewSchema(
			infolists.NewIconEntry("author.allowed").State(false),
			infolists.NewIconEntry("author.allowed").Requires("title").State(true),
		))
	view, err := actions.Lookup(posts, "view")
	if err != nil {
		t.Fatal(err)
	}
	posts.Pages(map[string]*filament.Page{"details": filament.NewResourcePage("/{record}").HeaderActions(view)})
	var queries []string
	client := newAppWithQueryListener(t, false, func(_ context.Context, query db.ExecutedQuery) {
		if strings.Contains(query.SQL, "choice_users") {
			queries = append(queries, query.SQL)
		}
	}, filament.NewPanel("app").GuestAccess().Resources(posts)).ActingAs(&projectUser{ID: 7})
	if err := model.Create(client.Context(), &choicePost{ID: 1, Title: "Draft", AuthorID: new(int64(2))}); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &choiceUser{ID: 2, Allowed: true}); err != nil {
		t.Fatal(err)
	}
	queries = nil
	open := call("headerActions.view", "prepareSurface", map[string]any{"surface": "modal"}, nil)
	client.PostJSON("/app/posts/1", open).AssertOK().
		AssertJSONPath("result.schema.0.props.boolean", true).
		AssertJSONPath("result.schema.1.props.boolean", false)
	posts.Attributes([]filament.ResourceAttribute{filament.NewAttribute("author.allowed").Readable(false)})
	client.PostJSON("/app/posts/1", open).AssertOK().AssertJSONPath("result.schema.0.props.boolean", false)
	if len(queries) != 0 {
		t.Fatalf("got %v, want no author lookup for fixed states", queries)
	}

	posts.Attributes([]filament.ResourceAttribute{filament.NewAttribute("author.allowed").Readable(func(ctx context.Context) (bool, error) {
		return db.Table("choice_users").WhereEq("allowed", true).Exists(ctx)
	})}).Infolist(filament.NewSchema(
		infolists.NewIconEntry("author.allowed").State(func(*filament.Context) (any, error) { return true, nil }),
		infolists.NewIconEntry("author.allowed").Default(false),
	))
	client.PostJSON("/app/posts/1", open).AssertOK().
		AssertJSONPath("result.schema.0.props.boolean", true).
		AssertJSONPath("result.schema.1.props.state", true).
		AssertJSONPath("result.schema.1.props.boolean", true)
	if len(queries) != 2 {
		t.Fatalf("got %v, want one readability check and one author lookup", queries)
	}
	posts.WithoutAttributes()
	if err := model.Create(client.Context(), &choicePost{ID: 2, Title: "No author"}); err != nil {
		t.Fatal(err)
	}
	client.PostJSON("/app/posts/2", open).AssertOK().
		AssertJSONPath("result.schema.0.props.boolean", true).
		AssertJSONPath("result.schema.1.props.state", false).
		AssertJSONPath("result.schema.1.props.boolean", true)

	posts.Attributes([]filament.ResourceAttribute{filament.NewAttribute("author.allowed")})
	view.FillForm(map[string]any{})
	client.PostJSON("/app/posts/2", open).AssertOK().AssertJSONPath("result.schema.1.props.boolean", false)
}

func TestIconEntriesKeepTheRelatedColumnTypeWhenAResourceHasNoAuthor(t *testing.T) {
	posts := filament.NewResource[choicePost]().Relationships(filament.NewRelationship[choiceUser]("author")).
		Attributes([]filament.ResourceAttribute{filament.NewAttribute("author.allowed")})
	client := newClient(t, filament.NewPanel("admin").GuestAccess().Resources(posts).Pages(filament.NewPage("edit").Content(filament.NewSchema(
		infolists.NewIconEntry("author.allowed").Default(false),
	).Subject(posts.GetRecordSubject(1)))))
	if err := model.Create(client.Context(), &choicePost{ID: 1, Title: "Draft"}); err != nil {
		t.Fatal(err)
	}
	client.Get(editPage).AssertOK().AssertProp("page.schema.0.props.state", false).AssertProp("page.schema.0.props.boolean", true)
	posts.WithoutRelationships()
	client.Get(editPage).AssertOK().AssertProp("page.schema.0.props.boolean", false)
}

func TestIconEntriesKeepTheTypeOfAProjectedResourceColumnWithoutExposingTheModel(t *testing.T) {
	projects := filament.NewResource[project]().Attributes([]filament.ResourceAttribute{filament.NewAttribute("active")})
	client := newClient(t, filament.NewPanel("admin").GuestAccess().Resources(projects).Pages(filament.NewPage("edit").Content(filament.NewSchema(
		infolists.NewIconEntry("active").Tooltip(func(ctx *filament.Context) (string, error) {
			values, err := ctx.Subject[map[string]any]()
			if err != nil || len(*values) != 1 || (*values)["active"] != false {
				return "", errors.New("expected only the readable active column")
			}

			return "Inactive", nil
		}),
	).Subject(projects.GetRecordSubject(1)))))
	if err := model.Create(client.Context(), &project{ID: 1, Name: "Private project"}); err != nil {
		t.Fatal(err)
	}
	client.Get(editPage).AssertOK().AssertDontSee("Private project").
		AssertProp("page.schema.0.props.boolean", true).
		AssertProp("page.schema.0.props.state", false).
		AssertProp("page.schema.0.props.tooltip", "Inactive")
}

func TestIconEntriesResolveOnlyTheSelectedFallbacksAndKeepTheOriginalStateForCallbacks(t *testing.T) {
	unusedIcon := func(*filament.Context) (string, error) { return "", errors.New("unused icon") }
	unusedColor := func(*filament.Context) (filament.Color, error) { return "", errors.New("unused color") }
	client := newPage(t,
		infolists.NewIconEntry("flags").State([]any{" ", 0, "0", false, json.Number("0.0")}).
			TrueIcon(unusedIcon).TrueColor(unusedColor).Boolean(false).
			FalseIcon(unusedIcon).WithoutFalseIcon().FalseIcon(filament.HeroiconClock).
			FalseColor(unusedColor).WithoutFalseColor(),
		infolists.NewIconEntry("status").State(shipped).TrueIcon(unusedIcon).TrueColor(unusedColor).Icon(filament.HeroiconStar),
		infolists.NewIconEntryFromAttribute(shipmentAttribute("status")).State("sent").TrueIcon(unusedIcon).TrueColor(unusedColor).
			Color(func(ctx *filament.Context) (filament.Color, error) {
				if ctx.EntryState() != "sent" {
					return "", errors.New("expected the stored key")
				}

				return filament.ColorInfo, nil
			}),
		infolists.NewIconEntry("undone").State(true).TrueIcon(unusedIcon).TrueColor(unusedColor).Boolean(false),
		infolists.NewIconEntry("suppressed").State(shipped).WithoutIcon().WithoutColor().WithoutTrueIcon().TrueColor(filament.ColorWarning),
	)
	client.Get(editPage).AssertOK().
		AssertProp("page.schema.0.props.items.0.boolean", true).
		AssertProp("page.schema.0.props.items.1.falseIcon", filament.HeroiconClock).
		AssertPropMissing("page.schema.0.props.items.2.falseColor").
		AssertProp("page.schema.0.props.items.3.falseIcon", filament.HeroiconClock).
		AssertProp("page.schema.1.props.icon", filament.HeroiconStar).
		AssertProp("page.schema.1.props.color", "success").
		AssertProp("page.schema.2.props.state", "Shipped").
		AssertProp("page.schema.2.props.icon", filament.HeroiconTruck).
		AssertProp("page.schema.2.props.color", "info").
		AssertProp("page.schema.3.props.boolean", false).
		AssertProp("page.schema.4.props.trueIcon", false).
		AssertProp("page.schema.4.props.trueColor", "warning")
}

func TestIconEntriesRestoreLiveStateForScalarDefaultsAndResolveEnumsOnTheServer(t *testing.T) {
	approved := filament.State("approved").IsTrue()
	client := newPage(t, forms.NewForm("form").Schema(filament.NewSchema(
		forms.NewCheckbox("approved"),
		infolists.NewIconEntry("approved").Default([]bool{true}).Default(false).
			TrueColor(filament.When(approved, filament.ColorInfo, filament.ColorSuccess)),
		infolists.NewIconEntry("status").State(filament.When(approved, "sent", "")).Default(shipped).
			Icon(filament.When(approved, filament.HeroiconClock, "")),
		infolists.NewIconEntryFromAttribute(shipmentAttribute("status")).State(filament.When(approved, "sent", "")),
	).FromState(true)))
	const schema = "page.schema.0.schema."
	client.Get(editPage).AssertOK().
		AssertProp(schema+"1.expressions.state", stateEntryRule("approved", false)).
		AssertProp(schema+"1.expressions.trueColor.if.1.value", "info").
		AssertProp(schema+"2.props.state", "Shipped").
		AssertProp(schema+"2.expressions.icon.if.2.value", filament.HeroiconTruck).
		AssertPropMissing(schema + "2.expressions.state").
		AssertPropMissing(schema + "3.expressions.state")
}

func TestIconEntriesRestoreDefaultsForEmptyIconsAndColors(t *testing.T) {
	approved := filament.State("approved").IsTrue()
	client := newPage(t, forms.NewForm("form").Schema(filament.NewSchema(
		forms.NewCheckbox("approved"),
		infolists.NewIconEntry("paid").State(true).TrueIcon("").TrueColor(filament.Color("")),
		infolists.NewIconEntry("shipped").State(true).
			TrueIcon(func(*filament.Context) (string, error) { return "", nil }).
			TrueColor(func(*filament.Context) (filament.Color, error) { return "", nil }),
		infolists.NewIconEntry("delivered").State(false).
			Icon(filament.When(approved, filament.HeroiconStar, "")).
			Color(filament.When(approved, filament.ColorInfo, "")).
			FalseIcon(filament.When(approved, filament.HeroiconClock, "")).
			FalseColor(filament.When(approved, "", filament.ColorWarning)),
	)))
	const schema = "page.schema.0.schema."
	client.Get(editPage).AssertOK().
		AssertPropMissing(schema+"1.props.trueIcon").
		AssertPropMissing(schema+"1.props.trueColor").
		AssertPropMissing(schema+"2.props.trueIcon").
		AssertPropMissing(schema+"2.props.trueColor").
		AssertPropMissing(schema+"3.props.falseIcon").
		AssertProp(schema+"3.props.falseColor", "warning").
		AssertProp(schema+"3.expressions.icon.if.2.value", nil).
		AssertProp(schema+"3.expressions.color.if.2.value", nil).
		AssertProp(schema+"3.expressions.falseIcon.if.2.value", nil).
		AssertProp(schema+"3.expressions.falseColor.if.1.value", nil).
		AssertProp(schema+"3.expressions.falseIcon.if.1.value", filament.HeroiconClock)
}

func TestIconEntriesPreserveNativeListItemsAndRejectInvalidStateAndSizes(t *testing.T) {
	client := newPage(t, infolists.NewIconEntry("codes").State([]any{entryCustomerID(9007199254740993), entryStatus("ready")}).
		Boolean(func(ctx *filament.Context) (bool, error) {
			_, isNumber := ctx.EntryState().(entryCustomerID)

			return isNumber, nil
		}))
	client.Get(editPage).AssertOK().
		AssertProp("page.schema.0.props.items.0.state", "9007199254740993").
		AssertProp("page.schema.0.props.items.0.boolean", true).
		AssertProp("page.schema.0.props.items.1.state", "ready").
		AssertProp("page.schema.0.props.items.1.boolean", false)

	for _, entry := range []*infolists.IconEntry{
		infolists.NewIconEntry("invalid").State([]any{map[string]any{"private": true}}),
		infolists.NewIconEntry("invalid").State([]any{[]bool{true}}),
		infolists.NewIconEntry("invalid").State(true).TrueColor(filament.Color("not valid")),
		infolists.NewIconEntry("invalid").State(true).Color(filament.When(filament.State("active").IsTrue(), "not valid", filament.ColorInfo)),
		infolists.NewIconEntry("invalid").State(false).FalseColor(filament.When(filament.State("active").IsTrue(), "not valid", filament.ColorInfo)),
		infolists.NewIconEntry("invalid").State(true).Size(filament.When(filament.State("large").IsTrue(), filament.IconSize("3xl"), filament.IconSizeSmall)),
	} {
		newPage(t, entry).Get(editPage).AssertInternalServerError()
	}
}
