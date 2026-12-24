# سناریوهای آزمون و ضبط ویدیو

فرمان‌ها را از ریشهٔ مخزن اجرا کنید. برای هر نمونهٔ HTTP، `--noproxy '*'` اتصال مستقیم به نام‌های داخلی Compose را برقرار می‌کند.

### ۱. راه‌اندازی و تغییر پورت

```sh
docker compose up --build -d
docker compose exec -T client-a curl --noproxy '*' -i http://portal.test:8080/
```

در `config/proxy.json` پورت HTTP را موقتاً از `:8080` به `:8180` تغییر دهید. اجرای دوباره با `--no-build` باید روی پورت جدید جواب بدهد.

```sh
HTTP_CONTAINER_PORT=8180 docker compose up -d --no-build --force-recreate proxy
docker compose exec -T client-a curl --noproxy '*' -i http://portal.test:8180/
```

برای سناریوهای بعدی، پورت JSON را به `:8080` و نگاشت Compose را به مقدار قبلی برگردانید.

```sh
HTTP_CONTAINER_PORT=8080 docker compose up -d --no-build --force-recreate proxy
```

### ۲. مسیر، دامنه و متد

```sh
docker compose exec -T client-a curl --noproxy '*' -i http://portal.test:8080/
docker compose exec -T client-a curl --noproxy '*' -i http://mirror.test:8080/
docker compose exec -T client-a curl --noproxy '*' -i http://portal.test:8080/other
docker compose exec -T client-a curl --noproxy '*' -i http://portal.test:8080/api/echo
```

مقصدها به‌ترتیب `frontend-a`، `frontend-b`، `frontend-b` و `frontend-a` هستند. همان مسیر آخر در سناریوی بعد با POST باید به API برود.

### ۳. بدنه، وضعیت و هدر HTTP

```sh
docker compose exec -T client-a curl --noproxy '*' -i \
  -H 'Content-Type: text/plain' --data-binary 'phase-one payload' \
  http://portal.test:8080/api/echo
docker compose exec -T client-a curl --noproxy '*' --no-buffer \
  http://portal.test:8080/api/stream
```

در POST، وضعیت `201`، هدر `X-Backend: api` و بدنهٔ یکسان را بررسی کنید. در درخواست دوم سه خط با فاصله به کلاینت می‌رسند.

### ۴. حذف هدرهای Connection در دو جهت

```sh
docker compose exec -T client-a curl --noproxy '*' -i \
  -H 'Connection: X-Test' -H 'X-Test: request' \
  'http://portal.test:8080/api/inspect?from=client-a'
```

در JSON مقدار `x_test` باید خالی و `connection` برابر `close` باشد. مقدار `host` باید `api:3000` باشد و `target` باید query را حفظ کند. در هدر پاسخ، `X-Test` نباید وجود داشته باشد. `Connection: close` هدر اتصال جدید به کلاینت است.

### ۵. Round Robin

```sh
docker compose restart proxy
for i in 1 2 3 4; do
  docker compose exec -T client-a curl --noproxy '*' -fsS http://portal.test:8080/website
done
```

عنوان HTML باید به‌ترتیب `frontend-a`، `frontend-b`، `frontend-a` و `frontend-b` باشد.

### ۶. محدودیت نرخ

در JSON مقدار `requests` را `3` و `window_seconds` را `60` بگذارید. پس از restart درخواست‌ها را در پنجرهٔ تازه ارسال کنید.

```sh
docker compose restart proxy
for i in 1 2 3 4; do
  docker compose exec -T client-a curl --noproxy '*' -sS -o /dev/null -w '%{http_code}\n' http://portal.test:8080/
done
docker compose exec -T client-b curl --noproxy '*' -i http://portal.test:8080/
```

برای کلاینت اول سه `200` و سپس `429` همراه با `Retry-After` انتظار می‌رود. کلاینت دوم باید `200` بگیرد. پس از گذشت پنجره، کلاینت اول باید دوباره `200` بگیرد. سپس سقف را به `100` برگردانید و پراکسی را restart کنید.

### ۷. SSH و درخواست هم‌زمان HTTP

در یک ترمینال به SSH وصل شوید. `hostname` باید `ssh-backend` را چاپ کند.

```sh
docker compose exec client-a ssh -p 2222 -i /lab-keys/id_ed25519 \
  -o IdentitiesOnly=yes -o HostKeyAlias=ssh-backend \
  -o UserKnownHostsFile=/lab-keys/known_hosts -o StrictHostKeyChecking=yes lab@proxy
```

نشست SSH را باز نگه دارید و در ترمینال دوم HTTP بفرستید.

```sh
docker compose exec -T client-b curl --noproxy '*' -i http://portal.test:8080/
```

پس از دریافت `200`، با `exit` نشست SSH را ببندید.

### ۸. قطع سرویس مقصد

```sh
docker compose stop frontend-b
docker compose exec -T client-a curl --noproxy '*' -i http://portal.test:8080/other
docker compose exec -T client-a curl --noproxy '*' -i http://portal.test:8080/
docker compose start frontend-b
```

اولین درخواست باید `502` و دومی باید `200` بگیرد.

### ۹. تطبیق لاگ با درخواست

```sh
docker compose exec -T client-a curl --noproxy '*' -i http://portal.test:8080/
docker compose exec -T proxy tail -n 20 /logs/proxy.jsonl
```

مقدار `X-Request-ID` پاسخ را با `request_id` رویدادهای `forwarding` و `finished` پیدا کنید و مقصد و وضعیت را در گزارش آزمون کنار شناسه بنویسید.
