# راهنمای اجرای سناریوهای آزمایشی فاز اول پروژه شبکه‌های کامپیوتری

## طراحی و پیاده‌سازی پراکسی معکوس (Reverse Proxy)

این فایل به‌عنوان راهنمای همراه ویدیوی تحویل فاز اول پروژه تهیه شده است. در ادامه، ۹ سناریوی خواسته‌شده در صورت پروژه به‌ترتیب، به همراه هدف آزمایش، دستورات اجرا و خروجی مورد انتظار ارائه شده‌اند. خروجی‌های این فایل نمونه و معیار بررسی صحت عملکرد هستند؛ خروجی واقعی و اجرای مراحل در ویدیوی همراه نمایش داده می‌شوند. مدت ویدیوی تحویل طبق صورت پروژه حداکثر ۱۵ دقیقه است.

مخزن پروژه: [CN_Reverse_Proxy_Phase1](https://github.com/ahmotiei/CN_Reverse_Proxy_Phase1)

## آماده‌سازی محیط اجرا

تمام دستورات، به‌جز دستورهای داخل نشست SSH، در ترمینال Bash و از مسیر اصلی پروژه اجرا می‌شوند.

```bash
cd ~/CN_Reverse_Proxy_Phase1
```

در فایل `config/proxy.json` تنظیمات اولیه به شرح زیر هستند:

- پورت شنونده HTTP: `8080`
- پورت شنونده TCP/SSH: `2222`
- محدودیت نرخ: ۱۰۰ درخواست برای هر IP در پنجره ۶۰ ثانیه‌ای

```json
"rate_limit": {"requests": 100, "window_seconds": 60}
```

برای جلوگیری از تداخل ساخت هم‌زمان Imageهای مشترک و صرفه‌جویی در زمان ضبط، می‌توان پیش از ضبط Imageها را به‌صورت ترتیبی آماده کرد:

```bash
docker compose --parallel 1 build
```

---

## سناریو ۱ ـ راه‌اندازی پروژه و خواندن فایل تنظیمات

**هدف:** اجرای سرویس‌ها در Docker و اثبات امکان تغییر پورت شنونده HTTP بدون تغییر کد یا ساخت مجدد Image.

### ۱.۱. راه‌اندازی سرویس‌ها

```bash
docker compose --parallel 1 up --build -d
docker compose ps
```

در صورت تکرار خطای ساخت هم‌زمان Imageها، از روش جایگزین زیر استفاده می‌شود:

```bash
docker compose --parallel 1 build
docker compose up -d --no-build
docker compose ps
```

**خروجی مورد انتظار:** هر هفت سرویس `proxy`، `client-a`، `client-b`، `frontend-a`، `frontend-b`، `api` و `ssh-backend` در وضعیت `Up` قرار دارند و `ssh-backend` دارای وضعیت `healthy` است. نگاشت پورت‌های پراکسی نیز به‌صورت `127.0.0.1:18080->8080/tcp` و `127.0.0.1:2222->2222/tcp` مشاهده می‌شود.

### ۱.۲. ارسال درخواست روی پورت اولیه

```bash
docker compose exec -T client-a curl --noproxy '*' -si http://portal.test:8080/
```

**خروجی مورد انتظار:**

```http
HTTP/1.1 200 OK
X-Backend: frontend-a
```

### ۱.۳. تغییر پورت HTTP

```bash
nano config/proxy.json
```

مقدار `"listen": ":8080"` را به `"listen": ":8180"` تغییر می‌دهیم. پس از ذخیره فایل (`Ctrl+O`، سپس `Enter` و `Ctrl+X`)، دستورات زیر را اجرا می‌کنیم:

```bash
HTTP_CONTAINER_PORT=8180 docker compose up -d --no-build --force-recreate proxy
docker compose exec -T client-a curl --noproxy '*' -si http://portal.test:8180/
```

**خروجی مورد انتظار:** پراکسی بدون Build مجدد روی پورت جدید پاسخ می‌دهد:

```http
HTTP/1.1 200 OK
X-Backend: frontend-a
```

### ۱.۴. بازگرداندن پورت اولیه

```bash
nano config/proxy.json
```

مقدار پورت HTTP را مجدداً به `8080` تغییر داده و فایل را ذخیره می‌کنیم:

```bash
HTTP_CONTAINER_PORT=8080 docker compose up -d --no-build --force-recreate proxy
```

---

## سناریو ۲ ـ مسیریابی بر اساس دامنه و مسیر (Routing)

**هدف:** بررسی انتخاب سرور مقصد بر اساس دامنه و مسیر درخواست HTTP.

```bash
docker compose exec -T client-a curl --noproxy '*' -si http://portal.test:8080/
docker compose exec -T client-a curl --noproxy '*' -si http://mirror.test:8080/
docker compose exec -T client-a curl --noproxy '*' -si http://portal.test:8080/other
docker compose exec -T client-a curl --noproxy '*' -si http://portal.test:8080/api/echo
```

**خروجی مورد انتظار:**

| درخواست | وضعیت HTTP | مقدار X-Backend |
| --- | --- | --- |
| `GET portal.test/` | 200 OK | `frontend-a` |
| `GET mirror.test/` | 200 OK | `frontend-b` |
| `GET portal.test/other` | 200 OK | `frontend-b` |
| `GET portal.test/api/echo` | 200 OK | `frontend-a` |

تفاوت پاسخ دو دامنه با مسیر یکسان، صحت مسیریابی بر اساس دامنه را نشان می‌دهد. تفاوت مقصد مسیرهای `/` و `/other` در دامنه `portal.test` نیز مسیریابی بر اساس مسیر را تأیید می‌کند. مسیریابی بر اساس متد در سناریوی بعد بررسی می‌شود.

---

## سناریو ۳ ـ انتقال درخواست و پاسخ HTTP (Parser و Forwarder)

**هدف:** بررسی تحلیل درخواست POST، انتقال کامل بدنه، انتخاب مقصد بر اساس متد و دریافت پاسخ HTTP.

### ۳.۱. ارسال درخواست POST دارای بدنه

```bash
docker compose exec -T client-a curl --noproxy '*' -sv \
  -H 'Content-Type: text/plain' \
  --data-binary 'phase-one payload' \
  http://portal.test:8080/api/echo
echo
```

**خروجی مورد انتظار (بخش‌های مهم):**

```text
> POST /api/echo HTTP/1.1
> Content-Type: text/plain
> Content-Length: 17

< HTTP/1.1 201 Created
< X-Backend: api
< Content-Length: 17

phase-one payload
```

بدنه ۱۷ بایتی بدون تغییر بازگردانده می‌شود. در حالی که درخواست GET به همین مسیر به `frontend-a` هدایت شده بود، درخواست POST به `api` ارسال می‌شود.

### ۳.۲. آزمایش تکمیلی انتقال جریانی پاسخ (Streaming)

```bash
docker compose exec -T client-a curl --noproxy '*' -si --no-buffer \
  http://portal.test:8080/api/stream
```

**خروجی مورد انتظار:**

```text
HTTP/1.1 200 OK
X-Backend: api
Transfer-Encoding: chunked

first
second
third
```

سه خط پاسخ باید به‌تدریج و با فاصله حدود نیم ثانیه نمایش داده شوند. گزینه `--no-buffer` برای نمایش فوری داده‌های دریافتی در curl استفاده شده است.

---

## سناریو ۴ ـ پردازش هدرهای اتصال (Encoder)

**هدف:** بررسی حذف هدرهای وابسته به اتصال (Hop-by-Hop) در هر دو جهت و بازنویسی هدرهای لازم برای ارسال به سرور مقصد.

```bash
docker compose exec -T client-a curl --noproxy '*' -si \
  -H 'Connection: X-Test' \
  -H 'X-Test: request' \
  'http://portal.test:8080/api/inspect?from=client-a'
```

**خروجی مورد انتظار:** پاسخ `200 OK` از سرور `api` به همراه یک بدنه JSON که مقادیر زیر را دارد:

| فیلد | مقدار مورد انتظار |
| --- | --- |
| `x_test` | `""` (رشته خالی) |
| `connection` | `close` |
| `host` | `api:3000` |
| `forwarded_for` | آدرس IP کلاینت اول |
| `request_id` | همان شناسه موجود در هدر `X-Request-ID` |
| `method` | `GET` |
| `target` | `/api/inspect?from=client-a` |

هدر `X-Test: response` نیز نباید در پاسخ دریافتی کلاینت وجود داشته باشد. مقدار `Connection: close` به اتصال جدید مربوط است و مقدار اولیه `X-Test` در هدر Connection منتقل نشده است. بنابراین حذف هدرهای وابسته به اتصال در هر دو جهت بررسی می‌شود.

---

## سناریو ۵ ـ توزیع بار به روش Round Robin

**هدف:** بررسی انتخاب نوبتی سرورهای مقصد در گروه `fronts`.

ابتدا پراکسی را مجدداً راه‌اندازی می‌کنیم تا شمارنده توزیع بار از ابتدا شروع شود:

```bash
docker compose restart proxy

for i in 1 2 3 4; do
  echo "Request $i:"
  docker compose exec -T client-a curl --noproxy '*' -fsS http://portal.test:8080/website
  echo
done
```

**خروجی مورد انتظار:** عنوان و محتوای HTML هر درخواست به ترتیب زیر، نام سرور پاسخ‌دهنده را نشان می‌دهد:

| شماره درخواست | سرور پاسخ‌دهنده |
| --- | --- |
| ۱ | `frontend-a` |
| ۲ | `frontend-b` |
| ۳ | `frontend-a` |
| ۴ | `frontend-b` |

در این آزمایش، هر فرانت‌اند دو درخواست از چهار درخواست را دریافت می‌کند.

---

## سناریو ۶ ـ محدودکننده نرخ (Rate Limiter)

**هدف:** بررسی الگوریتم Fixed Window، اعمال مستقل محدودیت برای هر IP و بازنشانی شمارنده پس از پایان پنجره زمانی.

### ۶.۱. تنظیم محدودیت سه درخواست در دقیقه

```bash
nano config/proxy.json
```

مقدار `requests` را از ۱۰۰ به ۳ تغییر می‌دهیم و طول پنجره را برابر ۶۰ ثانیه نگه می‌داریم:

```json
"rate_limit": {"requests": 3, "window_seconds": 60}
```

### ۶.۲. ارسال درخواست از دو کلاینت

پس از ذخیره فایل، دستورات زیر را پشت سر هم اجرا می‌کنیم تا درخواست‌ها در یک پنجره زمانی ارسال شوند:

```bash
docker compose restart proxy

for i in 1 2 3; do
  echo "Client A - Request $i:"
  docker compose exec -T client-a curl --noproxy '*' -sS -o /dev/null -w '%{http_code}\n' http://portal.test:8080/
done

echo "Client A - Request 4:"
docker compose exec -T client-a curl --noproxy '*' -si http://portal.test:8080/

echo "Client B - Request 1:"
docker compose exec -T client-b curl --noproxy '*' -si http://portal.test:8080/
```

**خروجی مورد انتظار:**

| درخواست | وضعیت HTTP |
| --- | --- |
| درخواست اول `client-a` | 200 OK |
| درخواست دوم `client-a` | 200 OK |
| درخواست سوم `client-a` | 200 OK |
| درخواست چهارم `client-a` | 429 Too Many Requests |
| درخواست اول `client-b` | 200 OK |

در پاسخ چهارم کلاینت اول، هدر `Retry-After` نیز وجود دارد که زمان باقی‌مانده تا پنجره بعدی را بر حسب ثانیه نشان می‌دهد (حداکثر ۶۰ ثانیه).

### ۶.۳. بررسی بازنشانی محدودیت

بدون راه‌اندازی مجدد پراکسی یا تغییر فایل تنظیمات، ۶۰ ثانیه صبر کرده و دوباره از کلاینت اول درخواست ارسال می‌کنیم:

```bash
sleep 60
docker compose exec -T client-a curl --noproxy '*' -si http://portal.test:8080/
```

**خروجی مورد انتظار:**

```http
HTTP/1.1 200 OK
X-Backend: frontend-a
```

### ۶.۴. بازگرداندن تنظیمات اولیه

```bash
nano config/proxy.json
```

مقدار `requests` را به ۱۰۰ بازگردانده و فایل را ذخیره می‌کنیم:

```json
"rate_limit": {"requests": 100, "window_seconds": 60}
```

```bash
docker compose restart proxy
```

---

## سناریو ۷ ـ انتقال SSH و پردازش هم‌زمان ارتباطات

**هدف:** بررسی انتقال دوطرفه جریان TCP و امکان پردازش هم‌زمان HTTP و SSH توسط پراکسی.

### ۷.۱. ترمینال اول: برقراری اتصال SSH

```bash
docker compose exec client-a ssh -p 2222 \
  -i /lab-keys/id_ed25519 \
  -o IdentitiesOnly=yes \
  -o HostKeyAlias=ssh-backend \
  -o UserKnownHostsFile=/lab-keys/known_hosts \
  -o StrictHostKeyChecking=yes lab@proxy
```

پس از ورود به نشست SSH، دو دستور زیر را جداگانه اجرا می‌کنیم:

```bash
hostname
whoami
```

**خروجی مورد انتظار:**

```text
ssh-backend
lab
```

نشست SSH را باز نگه می‌داریم.

### ۷.۲. ترمینال دوم: ارسال درخواست HTTP

در ترمینال دیگری و در حالی که نشست SSH فعال است، دستورات زیر را اجرا می‌کنیم:

```bash
cd ~/CN_Reverse_Proxy_Phase1
docker compose exec -T client-b curl --noproxy '*' -si http://portal.test:8080/
```

**خروجی مورد انتظار:**

```http
HTTP/1.1 200 OK
X-Backend: frontend-a
```

دریافت پاسخ HTTP در حالی که نشست SSH برقرار است، پردازش هم‌زمان این دو نوع ارتباط را نشان می‌دهد. پس از نمایش هر دو ترمینال، در ترمینال اول از نشست SSH خارج می‌شویم:

```bash
exit
```

---

## سناریو ۸ ـ مدیریت خطای سرور مقصد (502 Bad Gateway)

**هدف:** بررسی رفتار پراکسی در زمان توقف یکی از سرورهای مقصد و ادامه سرویس‌دهی به سایر درخواست‌ها.

```bash
docker compose stop frontend-b

docker compose exec -T client-a curl --noproxy '*' -si http://portal.test:8080/other

docker compose exec -T client-a curl --noproxy '*' -si http://portal.test:8080/
```

**خروجی مورد انتظار:**

| درخواست | نتیجه |
| --- | --- |
| `/other` | `502 Bad Gateway` به دلیل توقف `frontend-b` |
| `/` | `200 OK` از `frontend-a` |

پراکسی خطای سرور متوقف‌شده را مدیریت می‌کند و سرور دیگر همچنان در دسترس است. پس از نمایش نتیجه، فرانت‌اند متوقف‌شده را مجدداً فعال می‌کنیم:

```bash
docker compose start frontend-b
```

---

## سناریو ۹ ـ ثبت و بررسی رویدادها (Logger)

**هدف:** بررسی ذخیره رویدادها در فایل لاگ و ردیابی درخواست با استفاده از شناسه مشترک.

```bash
docker compose exec -T client-a curl --noproxy '*' -si http://portal.test:8080/

docker compose exec -T proxy tail -n 3 /logs/proxy.jsonl
```

**خروجی مورد انتظار:** پاسخ `200 OK` از `frontend-a` به همراه هدر `X-Request-ID` و سه رکورد JSON Lines مربوط به همان درخواست:

| رویداد (`msg`) | مفهوم |
| --- | --- |
| `received` | دریافت درخواست کلاینت |
| `forwarding` | انتخاب مقصد و آغاز ارسال درخواست |
| `finished` | پایان پردازش درخواست |

در رکوردهای مرتبط، فیلدهای زیر متناسب با مرحله پردازش مشاهده می‌شوند:

- `request_id`: مطابق با `X-Request-ID` در پاسخ HTTP
- `client_ip`: آدرس IP کلاینت اول
- `protocol`: `http`
- `host`: `portal.test`
- `method`: `GET`
- `path`: `/`
- `destination`: `frontend-a:3000`
- `status`: `200` در رکورد `finished`

شناسه درخواست، زمان و IP ممکن است در هر اجرا متفاوت باشند. معیار اصلی موفقیت، تطابق شناسه پاسخ با رکوردهای لاگ همان درخواست است. اگر رویدادهای دیگری هم‌زمان ثبت شدند، می‌توان با استفاده از شناسه واقعی پاسخ، رکوردها را از فایل استخراج کرد:

```bash
docker compose exec -T proxy grep '<REQUEST_ID>' /logs/proxy.jsonl
```

در دستور بالا، `<REQUEST_ID>` باید با مقدار واقعی هدر `X-Request-ID` جایگزین شود.

---

## جمع‌بندی

این سناریوها به‌ترتیب راه‌اندازی و خواندن تنظیمات، مسیریابی، انتقال درخواست و پاسخ HTTP، پردازش هدرها، توزیع بار، محدودکننده نرخ، انتقال SSH، مدیریت خطای سرور مقصد و ثبت رویدادها را بررسی می‌کنند. معیار موفقیت هر مرحله، تطابق خروجی واقعی نمایش‌داده‌شده در ویدیو با نتایج مورد انتظار این راهنما است.

در پایان، پورت HTTP باید به `8080`، سقف محدودیت نرخ به ۱۰۰ درخواست در ۶۰ ثانیه و سرویس `frontend-b` به وضعیت فعال بازگشته باشد. برای بررسی وضعیت نهایی می‌توان دستور زیر را اجرا کرد:

```bash
docker compose ps
```