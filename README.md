# Async Minimal

A minimal FrankenPHP extension for request-scoped PHP jobs.

Project layout:

```text
module/   Native FrankenPHP/Caddy/PHP extension.
example/  Small runnable PHP app that demonstrates the extension.
```

It exposes three global PHP functions:

```php
$task = async(App\SleepJob::class, ['ms' => 250]);
$result = await($task, 2.0);
$workers = async_workers();
```

`async()` sends a JSON-compatible job payload to a FrankenPHP worker. `await()`
waits for the task result inside the same request. This is not a queue: tasks
are canceled when the request ends.

## Worker Contract

Jobs are plain PHP classes with a `handle(array $args): mixed` method. There is
no Composer package and no required interface.

```php
final class FetchPrice
{
    public function handle(array $args): array
    {
        return ['sku' => $args['sku'], 'price' => 42];
    }
}
```

The worker receives:

```php
['class' => App\FetchPrice::class, 'args' => ['sku' => 'A-100']]
```

and returns:

```php
['ok' => true, 'result' => $value]
['ok' => false, 'error' => 'message']
```

## Caddy

```caddyfile
{
    frankenphp

    async {
        worker worker.php
        num_threads 4
        max_wait 30s
    }
}
```

## Run The Smoke App

```bash
docker build -f example/Dockerfile -t async-minimal .
docker run --rm -p 8080:8080 async-minimal
curl http://localhost:8080
```

The response should show two sleeping jobs completing in roughly one sleep
duration, not the sum of both sleeps.

## Test

```bash
docker run --rm \
  -v "$PWD/module:/module" \
  -w /module \
  dunglas/frankenphp:1.12.3-builder-php8.5.6-trixie \
  sh -lc 'CGO_ENABLED=1 \
    CGO_CFLAGS="-D_GNU_SOURCE $(php-config --includes)" \
    CGO_CPPFLAGS="$(php-config --includes)" \
    CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" \
    /usr/local/go/bin/go test ./... -tags=nobadger,nomysql,nopgx,nowatcher'
```
