<?php

declare(strict_types=1);

use Filament\Upgrade\Rector\RenameDeprecatedForwardingMethodsRector;
use Rector\Config\RectorConfig;

return RectorConfig::configure()
    ->withRules([RenameDeprecatedForwardingMethodsRector::class]);
