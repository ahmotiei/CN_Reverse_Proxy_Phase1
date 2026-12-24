# فاز اول پراکسی معکوس

پراکسی با Go و سوکت‌های TCP پیاده‌سازی شده است و از روی فایل JSON، درخواست‌های HTTP/1.x و اتصال‌های TCP را به مقصدهای مشخص می‌فرستد. پردازش HTTP در پراکسی بدون بستهٔ `net/http` انجام می‌شود. سرویس‌های نمونهٔ HTTP جدا هستند و از `net/http` استفاده می‌کنند.

## اجرا

به Docker و Docker Compose v2 نیاز دارید. فرمان‌ها را از ریشهٔ مخزن اجرا کنید.

```sh
docker compose up --build -d
docker compose ps
docker compose exec -T client-a curl --noproxy '*' -i http://portal.test:8080/
```

دامنه‌های `portal.test` و `mirror.test` نام‌های مستعار پراکسی در شبکهٔ کلاینت‌ها هستند. از میزبان می‌توان با `curl -i http://127.0.0.1:18080/` به HTTP دسترسی داشت. HTTP و SSH روی میزبان فقط به loopback متصل می‌شوند. مقصدها تنها از شبکهٔ داخلی Compose قابل دسترسی‌اند.

| دامنه | مسیر و متد | مقصد |
| --- | --- | --- |
| `portal.test` | `/website` | `frontend-a` و `frontend-b` به ترتیب Round Robin |
| `portal.test` | `/other` | `frontend-b` |
| `portal.test` | `POST /api/echo` | API نمونه، پاسخ `201` و همان بدنه |
| `portal.test` | سایر متدها روی `/api/echo` | `frontend-a` |
| `portal.test` | `/api/inspect` و `/api/stream` | API نمونه |
| `portal.test` | `/` | `frontend-a` |
| `mirror.test` | `/` | `frontend-b` |

## تنظیمات

[`config/proxy.json`](config/proxy.json) هنگام راه‌اندازی خوانده می‌شود. هر شنونده آدرس `host:port` می‌گیرد. هر قاعدهٔ HTTP به یک گروه مقصد اشاره می‌کند. ابتدا `Host` بدون شمارهٔ پورت و سپس طولانی‌ترین پیشوند منطبق در مرز بخش‌های مسیر انتخاب می‌شود. در پیشوند برابر، تطابق صریح متد مقدم است. ترتیب تعریف، تساوی باقی‌مانده را مشخص می‌کند. مسیر و query هنگام ارسال به مقصد حفظ می‌شوند.

مقدار `rate_limit.requests` سقف HTTP برای هر IP در پنجرهٔ ثابت `window_seconds` است. سقف صفر محدودیت را غیرفعال می‌کند. پنجره‌ها از زمان شروع پراکسی محاسبه می‌شوند و IP از سوکت ورودی گرفته می‌شود.

برای اعمال تغییر فایل، `docker compose restart proxy` را اجرا کنید. اگر پورت داخلی HTTP را به `:8180` تغییر دادید، فرمان زیر نگاشت میزبان را هم بدون ساخت مجدد تصویر تغییر می‌دهد.

```sh
HTTP_CONTAINER_PORT=8180 docker compose up -d --no-build --force-recreate proxy
docker compose exec -T client-a curl --noproxy '*' -i http://portal.test:8180/
```

در صورت استفاده از فایل `.env`، می‌توانید `HTTP_CONTAINER_PORT` و `SSH_CONTAINER_PORT` را برای اعمال تنظیم در اجراهای بعدی آنجا نگه دارید. `HTTP_HOST_PORT` و `SSH_HOST_PORT` پورت‌های سمت میزبان را عوض می‌کنند.

## لاگ و توقف

```sh
docker compose exec -T proxy tail -n 30 /logs/proxy.jsonl
docker compose logs proxy
docker compose down
```

هر درخواست یک `X-Request-ID` دارد که در پاسخ و لاگ مشترک است. فایل لاگ در volume به نام `proxy-logs` می‌ماند. Compose کلیدهای اختصاصی محیط آزمایش SSH را در اولین راه‌اندازی تولید می‌کند. نمونهٔ اتصال SSH و مراحل نمایش سناریوهای PDF در [راهنمای آزمون](docs/demo.md) آمده است. [گزارش فنی](docs/report.md) توپولوژی و اجزای پیاده‌سازی را توضیح می‌دهد.
