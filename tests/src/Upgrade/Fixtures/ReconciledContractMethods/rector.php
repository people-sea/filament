<?php

declare(strict_types=1);

use Filament\Upgrade\Rector\RenameReconciledContractMethodsRector;
use Rector\Config\RectorConfig;

return RectorConfig::configure()
    ->withRules([RenameReconciledContractMethodsRector::class]);
