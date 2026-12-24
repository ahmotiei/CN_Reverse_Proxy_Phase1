# فاز اول پروژه شبکه‌های کامپیوتری — پراکسی معکوس (Reverse Proxy)

این پروژه یک پراکسی معکوس مبتنی بر سوکت‌های TCP است که با زبان Go پیاده‌سازی شده و در محیط Docker اجرا می‌شود. در پیاده‌سازی خود پراکسی از پکیج `net/http` استفاده نشده است. پراکسی درخواست‌های HTTP/1.x را بر اساس دامنه، مسیر و متد به سرور مناسب هدایت می‌کند و امکان انتقال دوطرفه ارتباطات TCP مانند SSH را نیز دارد.

## ۱. پیش‌نیازها

- Docker Engine یا Docker Desktop
- Docker Compose v2
- Git (در صورت دریافت پروژه از GitHub)
- دسترسی به Docker Hub برای اولین ساخت Imageها

برای بررسی نصب ابزارها، دستورهای زیر را اجرا کنید:

```bash
docker --version
docker compose version
```

نیازی به نصب Go، curl یا OpenSSH روی سیستم میزبان نیست؛ ابزارهای مورد نیاز در Imageهای مربوطه قرار دارند. دستورهای این راهنما برای محیط Linux یا یک پوسته سازگار با Bash نوشته شده‌اند.

## ۲. دریافت و اجرای پروژه

در صورت نیاز، مخزن پروژه را دریافت کنید:

```bash
git clone https://github.com/ahmotiei/CN_Reverse_Proxy_Phase1.git
cd CN_Reverse_Proxy_Phase1
```

تمام دستورهای بعدی باید از مسیر اصلی پروژه، در کنار فایل `docker-compose.yml` اجرا شوند.

برای ساخت Imageها و راه‌اندازی سرویس‌ها:

```bash
docker compose --parallel 1 up --build -d
```

در این دستور، گزینه `--parallel 1` برای جلوگیری از تداخل احتمالی هنگام ساخت Imageهای مشترک سرویس‌ها استفاده شده است. در صورت نیاز می‌توان ساخت و اجرا را در دو مرحله انجام داد:

```bash
docker compose --parallel 1 build
docker compose up -d --no-build
```

برای مشاهده وضعیت سرویس‌ها:

```bash
docker compose ps
```

باید هر هفت کانتینر در حال اجرا باشند و سرویس `ssh-backend` نیز وضعیت `healthy` داشته باشد.

اگر Imageهای پروژه قبلاً ساخته شده‌اند، برای اجرای مجدد پروژه، از جمله پس از خاموش یا راه‌اندازی مجدد سیستم، نیازی به Build مجدد نیست:

```bash
docker compose up -d --no-build
docker compose ps
```

## ۳. معماری و سرویس‌های پروژه

| سرویس | وظیفه | پورت داخلی |
| --- | --- | --- |
| `proxy` | دریافت، مسیریابی و انتقال درخواست‌ها و ارتباطات | 8080 و 2222 |
| `client-a` | کلاینت اول برای آزمایش HTTP و SSH | — |
| `client-b` | کلاینت دوم برای آزمایش HTTP و SSH | — |
| `frontend-a` | سرور فرانت‌اند اول | 3000 |
| `frontend-b` | سرور فرانت‌اند دوم | 3000 |
| `api` | آزمایش بدنه، هدرها و پاسخ جریانی HTTP | 3000 |
| `ssh-backend` | سرور مقصد SSH | 22 |

پروژه از دو شبکه Docker استفاده می‌کند. شبکه `clients` شامل کلاینت‌ها و پراکسی است و شبکه داخلی `upstreams` شامل پراکسی و سرورهای مقصد است. دامنه‌های `portal.test` و `mirror.test` به‌عنوان نام‌های مستعار پراکسی در شبکه کلاینت‌ها تعریف شده‌اند.

```mermaid
flowchart LR
    subgraph C[clients]
        A[client-a]
        B[client-b]
    end
    P[proxy: 8080 / 2222]
    A --> P
    B --> P
    subgraph U[upstreams]
        F1[frontend-a:3000]
        F2[frontend-b:3000]
        API[api:3000]
        S[ssh-backend:22]
    end
    P -->|HTTP| F1
    P -->|HTTP| F2
    P -->|HTTP| API
    P -->|TCP| S
```

پراکسی عضو هر دو شبکه است. در تنظیمات پیش‌فرض، پورت HTTP داخلی 8080 به پورت 18080 میزبان و پورت SSH داخلی 2222 به پورت 2222 میزبان نگاشت شده‌اند. هر دو پورت تنها روی آدرس Loopback میزبان (`127.0.0.1`) منتشر می‌شوند.

## ۴. بررسی اولیه عملکرد HTTP

برای ارسال یک درخواست از داخل کانتینر کلاینت اول:

```bash
docker compose exec -T client-a curl --noproxy '*' -si http://portal.test:8080/
```

خروجی مورد انتظار شامل موارد زیر است:

```http
HTTP/1.1 200 OK
X-Backend: frontend-a
```

در صورت نصب بودن curl روی میزبان، می‌توان از طریق پورت منتشرشده نیز پراکسی را آزمایش کرد:

```bash
curl -i http://127.0.0.1:18080/
```

## ۵. قوانین مسیریابی

| دامنه | مسیر و متد | سرور مقصد |
| --- | --- | --- |
| `portal.test` | `/` (مسیر پیش‌فرض) | `frontend-a` |
| `mirror.test` | `/` | `frontend-b` |
| `portal.test` | `/other` | `frontend-b` |
| `portal.test` | `/website` | `frontend-a` و `frontend-b` به روش Round Robin |
| `portal.test` | `POST /api/echo` | `api` |
| `portal.test` | سایر متدها روی `/api/echo` | `frontend-a` |
| `portal.test` | `/api/inspect` و `/api/stream` | `api` |

برای نمونه، تفاوت مسیریابی دو دامنه با دستورهای زیر قابل مشاهده است:

```bash
docker compose exec -T client-a curl --noproxy '*' -si http://portal.test:8080/
docker compose exec -T client-a curl --noproxy '*' -si http://mirror.test:8080/
```

مقدار هدر `X-Backend` در پاسخ، سرور پاسخ‌دهنده را مشخص می‌کند.

## ۶. فایل تنظیمات پراکسی

تنظیمات اصلی در فایل `config/proxy.json` قرار دارند و هنگام راه‌اندازی پراکسی خوانده می‌شوند. این فایل شامل تعریف شنونده‌های HTTP و TCP، گروه‌های مقصد، دامنه‌ها، قوانین مسیریابی و محدودیت نرخ است.

تنظیمات پیش‌فرض عبارت‌اند از:

| تنظیم | مقدار |
| --- | --- |
| پورت شنونده HTTP | `8080` |
| پورت شنونده TCP/SSH | `2222` |
| `rate_limit.requests` | `100` |
| `rate_limit.window_seconds` | `60` |

برای اعمال تغییرات معمول فایل تنظیمات، بدون نیاز به ساخت مجدد Image، دستور زیر را اجرا کنید:

```bash
docker compose restart proxy
```

در صورت تغییر پورت HTTP داخلی از `:8080` به `:8180` در فایل JSON، برای اصلاح نگاشت پورت Docker نیز باید پراکسی دوباره ایجاد شود:

```bash
HTTP_CONTAINER_PORT=8180 docker compose up -d --no-build --force-recreate proxy
docker compose exec -T client-a curl --noproxy '*' -si http://portal.test:8180/
```

انتظار می‌رود پاسخ `200 OK` دریافت شود. برای بازگرداندن تنظیمات، ابتدا پورت فایل JSON را دوباره به `:8080` تغییر دهید و سپس اجرا کنید:

```bash
HTTP_CONTAINER_PORT=8080 docker compose up -d --no-build --force-recreate proxy
```

مقدار صفر برای `rate_limit.requests` محدودیت نرخ را غیرفعال می‌کند.

## ۷. نمونه اجرای قابلیت‌ها

### انتقال درخواست POST

```bash
docker compose exec -T client-a curl --noproxy '*' -si \
  -H 'Content-Type: text/plain' \
  --data-binary 'phase-one payload' \
  http://portal.test:8080/api/echo
echo
```

خروجی مورد انتظار: `201 Created`، هدر `X-Backend: api` و بدنه `phase-one payload`.

### بررسی بازنویسی هدرها

```bash
docker compose exec -T client-a curl --noproxy '*' -si \
  -H 'Connection: X-Test' -H 'X-Test: request' \
  'http://portal.test:8080/api/inspect?from=client-a'
```

در پاسخ JSON، مقدار `x_test` باید خالی و مقدار `host` برابر `api:3000` باشد. هدر `X-Test` نیز نباید در هدرهای پاسخ به کلاینت وجود داشته باشد.

### توزیع بار Round Robin

```bash
docker compose restart proxy
for i in 1 2 3 4; do
  echo "Request $i:"
  docker compose exec -T client-a curl --noproxy '*' -fsS http://portal.test:8080/website
done
```

در یک اجرای تازه و بدون درخواست هم‌زمان به همین گروه، ترتیب مورد انتظار `frontend-a`، `frontend-b`، `frontend-a` و `frontend-b` است.

### انتقال جریانی پاسخ

```bash
docker compose exec -T client-a curl --noproxy '*' -si --no-buffer \
  http://portal.test:8080/api/stream
```

سه خط `first`، `second` و `third` به‌تدریج دریافت می‌شوند.

### اتصال SSH

کلیدهای مخصوص محیط آزمایش SSH هنگام اولین راه‌اندازی به‌صورت خودکار ایجاد می‌شوند. برای اتصال از کلاینت اول به سرور SSH از طریق پراکسی:

```bash
docker compose exec client-a ssh -p 2222 \
  -i /lab-keys/id_ed25519 \
  -o IdentitiesOnly=yes \
  -o HostKeyAlias=ssh-backend \
  -o UserKnownHostsFile=/lab-keys/known_hosts \
  -o StrictHostKeyChecking=yes lab@proxy
```

پس از اتصال، دستورهای زیر را جداگانه در نشست SSH اجرا کنید:

```bash
hostname
whoami
```

خروجی مورد انتظار به‌ترتیب `ssh-backend` و `lab` است. برای خروج از نشست SSH از دستور `exit` استفاده کنید.

راهنمای کامل سناریوهای آزمایشی، شامل محدودیت نرخ، پردازش هم‌زمان HTTP و SSH و مدیریت خطای 502، در فایل [`docs/demo.md`](docs/demo.md) قرار دارد.

## ۸. مشاهده لاگ‌ها

پراکسی رویدادها را به‌صورت ساختاریافته و با فرمت JSON Lines در فایل `/logs/proxy.jsonl` ثبت می‌کند. برای مشاهده آخرین رکوردهای فایل لاگ:

```bash
docker compose exec -T proxy tail -n 20 /logs/proxy.jsonl
```

برای مشاهده خروجی لاگ کانتینر نیز می‌توان از دستور زیر استفاده کرد:

```bash
docker compose logs proxy
```

شناسه `X-Request-ID` در پاسخ HTTP با فیلد `request_id` در لاگ همان درخواست قابل تطبیق است. لاگ‌ها در Volume با نام `proxy-logs` نگهداری می‌شوند و با ایجاد مجدد کانتینر پراکسی از بین نمی‌روند.

## ۹. توقف پروژه و اجرای مجدد

برای توقف موقت سرویس‌ها:

```bash
docker compose stop
```

برای اجرای مجدد سرویس‌ها با Imageهای موجود:

```bash
docker compose up -d --no-build
```

برای توقف و حذف کانتینرها و شبکه‌های ایجادشده توسط Compose:

```bash
docker compose down
```

دستور `down` بدون گزینه `-v`، Volumeهای نام‌گذاری‌شده را حفظ می‌کند. از گزینه `-v` تنها زمانی استفاده کنید که قصد حذف داده‌های ذخیره‌شده، لاگ‌ها و کلیدهای SSH محیط آزمایش را داشته باشید.

## ۱۰. رفع مشکلات احتمالی

| مشکل | راهکار |
| --- | --- |
| تداخل نام Image هنگام Build | از `docker compose --parallel 1 build` استفاده کنید و سپس سرویس‌ها را با `docker compose up -d --no-build` اجرا کنید. |
| خطای `connection timed out` هنگام دریافت Image از Docker Hub | اتصال اینترنت و دسترسی به Docker Hub را بررسی کنید. اگر Imageهای قبلی کامل و متناسب با کد فعلی هستند، از `docker compose up -d --no-build` استفاده کنید. |
| خطای `service "client-a" is not running` | با `docker compose up -d --no-build` سرویس‌ها را راه‌اندازی کرده و با `docker compose ps` وضعیت آن‌ها را بررسی کنید. |
| دریافت `429 Too Many Requests` | محدودیت نرخ اعمال شده است؛ پس از پایان پنجره زمانی دوباره درخواست ارسال کنید یا تنظیمات را بررسی کنید. |
| دریافت `502 Bad Gateway` | وضعیت سرور مقصد، شبکه و تنظیمات آدرس مقصد را بررسی کنید. |

## ۱۱. ساختار فایل‌های پروژه

```text
CN_Reverse_Proxy_Phase1/
├── cmd/
│   ├── proxy/
│   │   ├── main.go
│   │   ├── config.go
│   │   ├── routing.go
│   │   ├── http.go
│   │   └── wire.go
│   └── backend/
│       └── main.go
├── config/
│   └── proxy.json
├── lab/
│   ├── Dockerfile.client
│   └── ssh/
├── docs/
│   ├── demo.md
│   └── report.md
├── Dockerfile
├── docker-compose.yml
├── go.mod
└── README.md
```

- `cmd/proxy`: کد اصلی پراکسی، شامل دریافت اتصال، تحلیل و بازسازی پیام، مسیریابی، توزیع بار، محدودکننده نرخ و انتقال پاسخ.
- `cmd/backend`: سرور نمونه HTTP برای آزمایش عملکرد پراکسی.
- `config`: تنظیمات پراکسی معکوس.
- `lab`: فایل‌های ساخت کلاینت‌ها و سرور SSH.
- `docs`: گزارش فنی و راهنمای سناریوهای آزمایشی.

## ۱۲. محدوده پیاده‌سازی فاز اول

پراکسی از HTTP/1.x با یک درخواست در هر اتصال و انتقال TCP دوطرفه پشتیبانی می‌کند. HTTPS termination، HTTP/2، تغییر پروتکل از طریق Upgrade و تونل HTTP با متد CONNECT در این فاز پیاده‌سازی نشده‌اند. ارتباط SSH به‌صورت جریان بایت و بدون تحلیل محتوای رمزنگاری‌شده منتقل می‌شود.

