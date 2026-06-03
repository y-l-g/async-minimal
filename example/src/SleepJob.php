<?php

declare(strict_types=1);

namespace App;

final class SleepJob
{
    /**
     * @param array{name?: string, ms?: int} $args
     */
    public function handle(array $args): array
    {
        $milliseconds = max(0, min(2000, (int) ($args['ms'] ?? 250)));
        usleep($milliseconds * 1000);

        return [
            'job' => $args['name'] ?? 'sleep',
            'slept_ms' => $milliseconds,
        ];
    }
}
