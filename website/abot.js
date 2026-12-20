/* A-bot v10 — roaming guide companion for Antigravity Cleaner.
   The robot physically flies to elements: guide tours move it step by step,
   and it reacts to the user's clicks by flying to the clicked control and explaining.
   One script tag on any page: <script src="abot.js" defer><\/script> */
(function(){
"use strict";
if(window.__abot) return; window.__abot = true;
var LANG = (document.documentElement.lang || "en").slice(0,2);
var RTL = ["fa","ar","ur"].indexOf(LANG) >= 0;
var REDUCED = matchMedia("(prefers-reduced-motion: reduce)").matches;

var L = {
 en:{ guide:"🧭 Guide me", ask:"💬 Ask A-bot", close:"Close", next:"Next", done:"Done", skip:"Skip tour", home:"🏠 Back home",
   hello:"Hi! I'm <b>A-bot</b> 🤖 I can fly around this page and show you everything, step by step. Press <b>Guide me</b> and follow me!",
   ph:"Ask about Cleaner, errors, install…", send:"Ask",
   tips:{ home:"New here? Press Guide me and I'll fly you through the page.",
     download:"Press Guide me and I'll walk you through the install, step by step.",
     trouble:"Stuck on an error? Tell me the code — 403, 429 — and I'll fly you to the fix.",
     faq:"Looking for something? Ask me, or let me guide you.",
     blog403:"This guide fixes the 403 region lock. Want me to show you the checker first?",
     check:"Press Start the Check — I'll fly to the score ring and watch with you.",
     generic:"Need a hand? Press Guide me and I'll show you around." },
   react:{ download:"Good choice! Next, pick your system and run the install command.",
     faq:"The FAQ has the common answers — or just ask me here.",
     issues:"Opening GitHub issues. Press Report in Cleaner first and paste the report there.",
     telegram:"See you in the community! Reports are welcome in the group.",
     check:"Great — I'll watch your score. Fingers crossed for 100!",
     generic:"Got it! Anything else you'd like me to show you?" },
   tour:{ home:[["a[href*='download']","Start here: download Cleaner free for your system."],["#features, .features","See what Cleaner fixes: 403 lock, 429 quota, proxy without TUN."],["a[href*='faq']","Questions? The FAQ covers the common ones — or ask me."]],
     download:[[".ostabs, .os-tabs, [data-os]","Choose your system first."],["code, .cmd","Run this one command — it installs Cleaner for you."],["a[href*='troubleshooting']","Hit a problem? Troubleshooting has the fixes."]],
     trouble:[["h1, h2","Find your error in this list — or tell me the code and I'll jump you there."],["a[href*='faq']","Still stuck? The FAQ and Telegram group can help."]],
     check:[[".runbtn","Press this button — I check 8 things in about 5 seconds."],[".scorebox","Your score lands here. 100 is a full pass."],["#install","Then install Cleaner here, step by step."]],
     generic:[["h1","This is the main topic of the page."],["a[href*='download']","You can download Cleaner free from here."]] },
   chips:["How do I install it?","Error 403 — what do I do?","Error 429 quota fix","Is it safe?","Proxy without TUN?","Will it delete my chats?"],
   community:{ title:"Community", channel:"📣 Telegram channel", group:"💬 Telegram group", report:"🐞 Send a report in the group", note:"Reports are welcome in the group: press Report in Cleaner, then share it there — we read every one." }, park:"⏸ Park A-bot", release:"▶ Release A-bot", whee:"Wheee!", dizzy:"Whoa… dizzy!", sleep:"Zzz…", wake:"I am awake! Need a hand?", roam:["Just looking around 👀","Nice page, right?","Press Guide me and I will show you everything.","I can fly to any button you press!"] },
 fa:{ guide:"🧭 راهنمایی‌ام کن", ask:"💬 از ربات A بپرس", close:"بستن", next:"بعدی", done:"تمام", skip:"رد کردن تور", home:"🏠 برگشت به خانه",
   hello:"سلام! من <b>ربات A</b> هستم 🤖 می‌توانم در صفحه پرواز کنم و همه‌چیز را قدم‌به‌قدم نشانتان بدهم. «راهنمایی‌ام کن» را بزنید و دنبالم بیایید!",
   ph:"دربارهٔ Cleaner، خطاها و نصب بپرسید…", send:"بپرس",
   tips:{ home:"تازه آمده‌اید؟ «راهنمایی‌ام کن» را بزنید تا در صفحه بچرخانمتان.",
     download:"«راهنمایی‌ام کن» را بزنید تا نصب را قدم‌به‌قدم نشانتان بدهم.",
     trouble:"روی خطایی گیر کرده‌اید؟ کدش را بگویید — ۴۰۳ یا ۴۲۹ — تا پرواز کنم سمت راه‌حلش.",
     faq:"دنبال چیزی می‌گردید؟ از من بپرسید یا بگذارید راهنمایی‌تان کنم.",
     blog403:"این راهنما قفل منطقه‌ای ۴۰۳ را رفع می‌کند. اول صفحهٔ بررسی را نشانتان بدهم؟",
     check:"«شروع بررسی» را بزنید؛ پرواز می‌کنم سمت حلقهٔ امتیاز و با هم تماشا می‌کنیم.",
     generic:"کمکی می‌خواهید؟ «راهنمایی‌ام کن» را بزنید تا صفحه را نشانتان بدهم." },
   react:{ download:"انتخاب خوبی است! حالا سیستمتان را انتخاب کنید و دستور نصب را اجرا کنید.",
     faq:"پرسش‌های متداول اینجاست؛ یا همین‌جا از من بپرسید.",
     issues:"در حال باز کردن ایشوهای گیت‌هاب. اول در Cleaner دکمهٔ Report را بزنید و گزارش را آنجا بچسبانید.",
     telegram:"در کامیونیتی می‌بینمتان! گزارش‌ها در گروه خوانده می‌شوند.",
     check:"عالی است؛ امتیازتان را تماشا می‌کنم. امیدوارم ۱۰۰ شود!",
     generic:"انجام شد! چیز دیگری هست که نشانتان بدهم؟" },
   tour:{ home:[["a[href*='download']","از اینجا شروع کنید: Cleaner را رایگان برای سیستمتان دانلود کنید."],["#features, .features","ببینید Cleaner چه چیزهایی را رفع می‌کند: قفل ۴۰۳، سهمیهٔ ۴۲۹ و پروکسی بدون TUN."],["a[href*='faq']","سؤالی دارید؟ پرسش‌های متداول اینجاست — یا از من بپرسید."]],
     download:[[".ostabs, .os-tabs, [data-os]","اول سیستمتان را انتخاب کنید."],["code, .cmd","همین یک دستور را اجرا کنید؛ Cleaner برایتان نصب می‌شود."],["a[href*='troubleshooting']","مشکل خوردید؟ عیب‌یابی راه‌حل‌ها را دارد."]],
     trouble:[["h1, h2","خطایتان را در این فهرست پیدا کنید — یا کدش را بگویید تا مستقیم ببرمتان آنجا."],["a[href*='faq']","هنوز گیرید؟ پرسش‌های متداول و گروه تلگرام کمک می‌کنند."]],
     check:[[".runbtn","این دکمه را بزنید؛ هشت چیز را در حدود ۵ ثانیه می‌سنجم."],[".scorebox","امتیازتان اینجا می‌آید؛ ۱۰۰ یعنی عبور کامل."],["#install","بعد Cleaner را همین‌جا قدم‌به‌قدم نصب کنید."]],
     generic:[["h1","موضوع اصلی صفحه این است."],["a[href*='download']","Cleaner را از اینجا رایگان دانلود کنید."]] },
   chips:["چطور نصبش کنم؟","خطای ۴۰۳ چه کار کنم؟","رفع خطای ۴۲۹","امن است؟","پروکسی بدون TUN؟","چت‌هایم حذف می‌شود؟"],
   community:{ title:"کامیونیتی", channel:"📣 کانال تلگرام", group:"💬 گروه تلگرام", report:"🐞 گزارش را در گروه بفرستید", note:"گزارش‌ها در گروه خوانده می‌شوند: در Cleaner دکمهٔ Report را بزنید و خروجی را همان‌جا بفرستید." }, park:"⏸ توقف ربات", release:"▶ آزاد کردن ربات", whee:"ووووی!", dizzy:"وای… سرم گیج رفت!", sleep:"خخخ…", wake:"بیدار شدم! کمکی می‌خواهی؟", roam:["دارم دور می‌زنم 👀","صفحهٔ قشنگی است، نه؟","«راهنمایی‌ام کن» را بزن تا همه‌چیز را نشانت بدهم.","هر دکمه‌ای بزنی پرواز می‌کنم همان‌جا!"] },
 ru:{ guide:"🧭 Проведи меня", ask:"💬 Спросить A-бота", close:"Закрыть", next:"Далее", done:"Готово", skip:"Пропустить тур", home:"🏠 Домой",
   hello:"Привет! Я <b>A-бот</b> 🤖 Я могу летать по странице и показывать всё шаг за шагом. Нажмите <b>Проведи меня</b> и следуйте за мной!",
   ph:"Спросите о Cleaner, ошибках, установке…", send:"Спросить",
   tips:{ home:"Вы здесь впервые? Нажмите «Проведи меня» — я покажу страницу.",
     download:"Нажмите «Проведи меня» — я проведу вас по установке шаг за шагом.",
     trouble:"Застряли на ошибке? Назовите код — 403 или 429 — и я прилечу к решению.",
     faq:"Что-то ищете? Спросите меня или позвольте провести вас.",
     blog403:"Этот гайд снимает блокировку 403. Сначала покажу проверку?",
     check:"Нажмите «Начать проверку» — я прилечу к кольцу оценки и посмотрю вместе с вами.",
     generic:"Нужна помощь? Нажмите «Проведи меня» — я всё покажу." },
   react:{ download:"Отличный выбор! Теперь выберите систему и выполните команду установки.",
     faq:"В FAQ есть частые ответы — или спросите меня здесь.",
     issues:"Открываю GitHub issues. Сначала нажмите Report в Cleaner и вставьте отчёт туда.",
     telegram:"До встречи в сообществе! Отчёты принимаются в группе.",
     check:"Отлично — слежу за вашей оценкой. Надеюсь на 100!",
     generic:"Готово! Показать что-нибудь ещё?" },
   tour:{ home:[["a[href*='download']","Начните здесь: скачайте Cleaner бесплатно для вашей системы."],["#features, .features","Посмотрите, что исправляет Cleaner: блокировку 403, квоту 429, прокси без TUN."],["a[href*='faq']","Вопросы? FAQ покрывает частые — или спросите меня."]],
     download:[[".ostabs, .os-tabs, [data-os]","Сначала выберите вашу систему."],["code, .cmd","Выполните эту одну команду — она установит Cleaner."],["a[href*='troubleshooting']","Проблема? В разделе устранения ошибок есть решения."]],
     trouble:[["h1, h2","Найдите вашу ошибку в списке — или назовите код, и я приведу вас к ней."],["a[href*='faq']","Всё ещё застряли? FAQ и Telegram-группа помогут."]],
     check:[[".runbtn","Нажмите эту кнопку — я проверю 8 вещей за 5 секунд."],[".scorebox","Здесь появится ваша оценка. 100 — полное прохождение."],["#install","Затем установите Cleaner здесь, шаг за шагом."]],
     generic:[["h1","Это главная тема страницы."],["a[href*='download']","Скачать Cleaner бесплатно можно здесь."]] },
   chips:["Как установить?","Ошибка 403 — что делать?","Исправить ошибку 429","Это безопасно?","Прокси без TUN?","Удалит ли мои чаты?"],
   community:{ title:"Сообщество", channel:"📣 Telegram-канал", group:"💬 Telegram-группа", report:"🐞 Отправить отчёт в группу", note:"Отчёты принимаются в группе: нажмите Report в Cleaner и поделитесь там — мы читаем каждый." }, park:"⏸ Остановить бота", release:"▶ Отпустить бота", whee:"Уиии!", dizzy:"Ох… кружится голова!", sleep:"Zzz…", wake:"Я проснулся! Помочь?", roam:["Просто осматриваюсь 👀","Хорошая страница, правда?","Нажмите «Проведи меня» — я всё покажу.","Я прилечу к любой кнопке, которую вы нажмёте!"] }
};
var t = L[LANG] || L.en;

var KB = [
 { k:["safe","امن","безопас","virus","trust"], a:"Yes — open source (Apache 2.0), fully offline, no telemetry, and every change is reversible with Restore (.agybak backups)." },
 { k:["403","region","کشور","регион"], a:"Error 403 = region lock. Use a supported-country VPN/proxy exit, install Cleaner and press Auto-Fix, and verify your Google account country with the official form. <a href='check-beta.html'>Test your connection</a>." },
 { k:["429","quota","سهمیه","квот"], a:"Error 429 = quota limit. Press the quota reset in Cleaner (or run <b>ag-cleaner clean</b>) — chats stay intact." },
 { k:["install","download","نصب","установ"], a:"Download Cleaner, press <b>Auto-Fix</b>, then <b>Launch IDE</b>. The <a href='download.html'>download page</a> has files and one-line commands per system." },
 { k:["proxy","vpn","tun","پروکسی","прокси"], a:"Cleaner auto-detects your local proxy (10808, 7890, 2080…) and routes only Antigravity through it — no TUN, no root." },
 { k:["chat","delete","چت","чат"], a:"No — Cleaner never deletes chats. The quota reset clears only rate-limit cache items." },
 { k:["restore","undo","برگردون","восстанов"], a:"Press <b>Restore</b> in Cleaner (or <b>ag-cleaner restore</b>) to undo everything from the automatic backups." },
 { k:["free","رایگان","бесплат","price"], a:"Completely free and open source (Apache 2.0). No account, no payment." },
 { k:["bug","error","report","مشکل","ошибк"], a:"Run <b>ag-cleaner doctor</b>, then press <b>Report</b> in Cleaner and share it in our <a href='https://t.me/WildlandsGP'>Telegram group</a> (reports are welcome there) or a <a href='https://github.com/dalroot/antigravity-cleaner/issues'>GitHub issue</a>." },
 { k:["check","score","امتیاز","очк"], a:"The checker scores your connection out of 100 and lists tasks to reach a full pass: <a href='check-beta.html'>open the checker</a>." }
];
function answer(q){ var s=" "+q.toLowerCase()+" ", best=null, bs=0;
  KB.forEach(function(e){ var sc=0; e.k.forEach(function(k){ if(s.indexOf(k.toLowerCase())>=0) sc+=k.length>3?2:1; }); if(sc>bs){bs=sc;best=e;} });
  return bs>0 ? best.a : "I don't have a ready answer for that. Try the <a href='faq.html'>FAQ</a>, <a href='troubleshooting.html'>troubleshooting</a>, or a <a href='https://github.com/dalroot/antigravity-cleaner/issues'>GitHub issue</a>."; }

function pageKey(){
  var p = location.pathname.toLowerCase();
  if(p.indexOf("check")>=0) return "check";
  if(p.indexOf("download")>=0) return "download";
  if(p.indexOf("troubleshoot")>=0) return "trouble";
  if(p.indexOf("faq")>=0) return "faq";
  if(p.indexOf("403")>=0) return "blog403";
  if(p.endsWith("/")||p.endsWith("index.html")||p.endsWith("antigravity-cleaner")||p.endsWith("antigravity-cleaner/")) return "home";
  return "generic";
}
var PK = pageKey();

var css = ""
+ "#abot{position:fixed;left:0;top:0;z-index:9999;font-family:Inter,system-ui,sans-serif;direction:"+(RTL?"rtl":"ltr")+";will-change:transform}"
+ "#abot .bot{width:58px;height:58px;cursor:pointer;filter:drop-shadow(0 10px 22px rgba(0,0,0,.35));animation:ab-bob 3.2s ease-in-out infinite}"
+ "@keyframes ab-bob{0%,100%{transform:translateY(0)}50%{transform:translateY(-6px)}}"
+ "#abot.flying .bot{animation:ab-lean .5s ease-in-out infinite alternate}"
+ "@keyframes ab-lean{from{transform:rotate(-7deg) translateY(-2px)}to{transform:rotate(7deg) translateY(2px)}}"
+ "#abot .eye{transform-origin:center;animation:ab-blink 4.6s infinite}"
+ "@keyframes ab-blink{0%,92%,100%{transform:scaleY(1)}95%{transform:scaleY(.08)}}"
+ "#abot .arm{transform-origin:18px 62px;animation:ab-wave 2.8s ease-in-out infinite}"
+ "@keyframes ab-wave{0%,100%{transform:rotate(0)}50%{transform:rotate(-16deg)}}"
+ "#abot.pointing .arm{animation:none;transform:rotate(-38deg)}"
+ "#abot .happy{animation:ab-hop .55s ease-in-out 3}"
+ "@keyframes ab-hop{0%,100%{transform:translateY(0)}40%{transform:translateY(-13px) rotate(-2deg)}}"
+ "#abot .ant{animation:ab-pulse 1.6s infinite}"
+ "@keyframes ab-pulse{0%,100%{opacity:1}50%{opacity:.3}}"
+ "#abot *,#abot *::before,#abot *::after{box-sizing:border-box}#abot .card{position:absolute;bottom:66px;"+(RTL?"left:0":"right:0")+";width:min(302px,88vw);max-height:min(70vh,560px);overflow-y:auto;border-radius:20px;padding:16px;padding-inline-end:46px;"
+ "background:rgba(24,27,38,.96);color:#f2f4fa;border:1px solid rgba(255,255,255,.16);backdrop-filter:blur(20px) saturate(160%);"
+ "box-shadow:0 20px 50px rgba(0,0,0,.45),inset 0 1px 0 rgba(255,255,255,.18);opacity:0;transform:translateY(10px) scale(.97);pointer-events:none;transition:opacity .3s,transform .3s}"
+ "#abot.flip .card{bottom:auto;top:66px}#abot.flipx .card{right:auto;left:0}"
+ "html[data-theme='light'] #abot .card{background:rgba(255,255,255,.97);color:#171a24;border-color:rgba(23,26,36,.12)}"
+ "#abot .card.open{opacity:1;transform:none;pointer-events:auto}"
+ "#abot .card p{font-size:13.5px;line-height:1.65;margin:0 0 10px}"
+ "#abot .card a{color:#38bdf8;text-decoration:none}#abot .mini{flex:1;text-align:center;font-size:11px;font-weight:700;border:1px solid rgba(128,128,128,.32);border-radius:999px;padding:8px 6px}"
+ "#abot .row{display:flex;gap:8px;flex-wrap:wrap}"
+ "#abot button{font:inherit;font-size:12.5px;font-weight:700;border-radius:999px;padding:11px 15px;min-height:44px;cursor:pointer;border:1px solid rgba(255,255,255,.2);background:rgba(255,255,255,.08);color:inherit}"
+ "html[data-theme='light'] #abot button{border-color:rgba(23,26,36,.15);background:rgba(23,26,36,.05)}"
+ "#abot button.pri{border:none;color:#fff;background:linear-gradient(92deg,#1d4ed8,#0284c7 55%,#0891b2)}"
+ "#abot .x{position:absolute;top:8px;"+(RTL?"left":"right")+":8px;width:32px;height:32px;min-height:32px;max-height:32px;padding:0;border-radius:50%;line-height:1}"
+ "#abot .msgs{display:flex;flex-direction:column;gap:8px;max-height:260px;overflow-y:auto;margin-bottom:10px;width:100%}"
+ "#abot .msg{max-width:92%;width:fit-content;border-radius:14px;padding:9px 12px;font-size:12.5px;line-height:1.65;overflow-wrap:break-word;word-break:normal;box-sizing:border-box}"
+ "#abot .msg.bot{background:rgba(255,255,255,.09);border:1px solid rgba(255,255,255,.14);align-self:flex-start}"
+ "#abot .msg.me{background:linear-gradient(120deg,#1d4ed8,#0ea5e9);color:#fff;align-self:flex-end}"
+ "#abot .askrow{display:flex;gap:7px}"
+ "#abot input{flex:1;background:rgba(255,255,255,.08);border:1px solid rgba(255,255,255,.18);border-radius:12px;padding:10px 12px;color:inherit;font-size:13px;outline:none;min-width:0}"
+ ".ab-hl{outline:3px solid #22d3ee !important;outline-offset:4px;border-radius:10px;transition:outline .3s;box-shadow:0 0 0 6px rgba(34,211,238,.18),0 0 32px rgba(34,211,238,.35) !important}"
+ "#ab-bar{position:fixed;left:50%;transform:translate(-50%,140%);bottom:16px;z-index:10000;width:min(560px,92vw);border-radius:18px;padding:14px 16px;background:rgba(24,27,38,.96);color:#f2f4fa;border:1px solid rgba(255,255,255,.16);backdrop-filter:blur(20px) saturate(160%);box-shadow:0 20px 50px rgba(0,0,0,.45);transition:transform .35s;font-family:Inter,system-ui,sans-serif;direction:"+(RTL?"rtl":"ltr")+"}"
+ "#ab-bar.show{transform:translate(-50%,0)}"
+ "#ab-bar p{font-size:13.5px;line-height:1.65;margin:0 0 10px}"
+ "#ab-bar .row{display:flex;gap:8px;flex-wrap:wrap}"
+ "#ab-bar button{font:inherit;font-size:12.5px;font-weight:700;border-radius:999px;padding:11px 15px;min-height:44px;cursor:pointer;border:1px solid rgba(255,255,255,.2);background:rgba(255,255,255,.08);color:inherit}"
+ "#abot .bot{cursor:grab;touch-action:none;user-select:none}#abot .bot:active{cursor:grabbing}"
+ "#abot .say{position:absolute;bottom:100%;left:50%;translate:-50% -6px;white-space:nowrap;background:#f2f4fa;color:#171a24;border-radius:10px;padding:4px 10px;font-size:12px;font-weight:700;opacity:0;pointer-events:none;transition:opacity .25s;box-shadow:0 8px 20px rgba(0,0,0,.3)}"
+ "#abot.talk .say{opacity:1}"
+ "#ab-park{position:fixed;inset-inline-start:10px;bottom:calc(10px + env(safe-area-inset-bottom));z-index:9998;background:rgba(24,27,38,.85);color:#f2f4fa;border:1px solid rgba(255,255,255,.16);border-radius:999px;padding:6px 11px;font:inherit;font-size:11px;font-weight:700;cursor:pointer;backdrop-filter:blur(12px);opacity:.55;transition:opacity .2s}#ab-park:hover,#ab-park:focus-visible{opacity:1}"
+ "#abot.sleepy .bot{animation:ab-sleep 3s ease-in-out infinite}#abot.sleepy .eye{animation:none;transform:scaleY(.08)}"
+ "@keyframes ab-sleep{0%,100%{transform:translateY(0) rotate(-2deg)}50%{transform:translateY(3px) rotate(2deg)}}"
+ "#abot.dizzy .bot{animation:ab-dizzy .5s ease-in-out 3}@keyframes ab-dizzy{0%,100%{transform:rotate(0)}25%{transform:rotate(-9deg)}75%{transform:rotate(9deg)}}"
+ "#abot .hidebtn{position:absolute;top:-4px;inset-inline-end:-4px;width:18px;height:18px;border-radius:50%;border:1px solid rgba(128,128,128,.35);background:rgba(20,22,34,.85);color:#f2f4fa;font-size:11px;line-height:1;cursor:pointer;opacity:0;transition:opacity .2s;z-index:3}#abot:hover .hidebtn,#abot:focus-within .hidebtn{opacity:1}"
+ "#abot .badge{position:absolute;top:-4px;"+(RTL?"left":"right")+":-4px;background:#e8c15a;color:#171a24;font-size:10px;font-weight:800;border-radius:999px;padding:2px 7px;animation:ab-pulse 1.4s infinite}"
+ (REDUCED ? "#abot .bot,#abot .eye,#abot .arm{animation:none !important}" : "");

var svg = '<svg class="bot" viewBox="0 0 120 120" role="img" aria-label="A-bot">'
+ '<defs><linearGradient id="abg" x1="0" y1="0" x2="1" y2="1">'
+ '<stop offset="0%" stop-color="#1d4ed8"/><stop offset="25%" stop-color="#2563eb"/><stop offset="45%" stop-color="#0ea5e9"/>'
+ '<stop offset="62%" stop-color="#38bdf8"/><stop offset="82%" stop-color="#22d3ee"/><stop offset="100%" stop-color="#67e8f9"/></linearGradient></defs>'
+ '<line x1="60" y1="8" x2="60" y2="20" stroke="#a1a1b3" stroke-width="3" stroke-linecap="round"/>'
+ '<circle class="ant" cx="60" cy="7" r="4.5" fill="#e8c15a"/>'
+ '<path class="arm" d="M22 66 Q8 60 7 48" fill="none" stroke="#2563eb" stroke-width="6" stroke-linecap="round"/>'
+ '<path d="M98 66 Q112 60 113 48" fill="none" stroke="#22d3ee" stroke-width="6" stroke-linecap="round"/>'
+ '<path d="M60 18 C74 18 84 44 96 84 C100 97 96 104 90 102 C80 98 72 74 60 74 C48 74 40 98 30 102 C24 104 20 97 24 84 C36 44 46 18 60 18 Z" fill="url(#abg)"/>'
+ '<g class="pupils"><ellipse class="eye" cx="50" cy="46" rx="6" ry="7.5" fill="#0a0a0c"/><ellipse class="eye" cx="70" cy="46" rx="6" ry="7.5" fill="#0a0a0c"/>'
+ '<circle cx="52" cy="43" r="2" fill="#fff"/><circle cx="72" cy="43" r="2" fill="#fff"/></g>'
+ '<path class="mouth" d="M52 61 Q60 66 68 61" fill="none" stroke="#0a0a0c" stroke-width="3.2" stroke-linecap="round"/>'
+ '<circle cx="40" cy="57" r="4" fill="#e8c15a" opacity=".5"/><circle cx="80" cy="57" r="4" fill="#e8c15a" opacity=".5"/></svg>';

function init(){
  if(sessionStorage.getItem("abot-dismissed")) return;
  var style = document.createElement("style"); style.textContent = css; document.head.appendChild(style);
  var root = document.createElement("div"); root.id = "abot";
  root.innerHTML = '<span class="say"></span>' + svg + '<span class="badge">!</span><button class="hidebtn" aria-label="Hide A-bot">×</button><div class="card" role="dialog"></div>';
  document.body.appendChild(root);
  var bot = root.querySelector(".bot"), card = root.querySelector(".card"), badge = root.querySelector(".badge");
  var bar = document.createElement("div"); bar.id = "ab-bar"; document.body.appendChild(bar);
  var barTimer = null;
  function showBar(html, buttons, autoHide){
    bar.innerHTML = '<p>'+html+'</p><div class="row">'+buttons+'</div>';
    bar.classList.add("show");
    document.body.style.paddingBottom = "190px";
    bar.querySelectorAll("button.pri").forEach(function(b){ b.style.cssText += ";background:linear-gradient(92deg,#1d4ed8,#0284c7 55%,#0891b2);color:#fff;border:none"; });
    clearTimeout(barTimer);
    if(autoHide) barTimer = setTimeout(hideBar, autoHide);
  }
  function hideBar(){ bar.classList.remove("show"); document.body.style.paddingBottom = ""; }
  var mouth = root.querySelector(".mouth"), pupils = root.querySelector(".pupils");
  var BW = 58, BH = 58;
  var pos = { x: 0, y: 0 }, tourIdx = -1, hl = null, flying = false, lastReact = 0;

  function homePos(){
    return { x: RTL ? 18 : document.documentElement.clientWidth - BW - 18, y: innerHeight - BH - 18 };
  }
  function place(x, y, animate){
    pos = { x: x, y: y };
    root.style.transition = (animate && !REDUCED) ? "transform 1.15s cubic-bezier(.45,.05,.25,1)" : "none";
    root.style.transform = "translate(" + x + "px," + y + "px)";
    root.classList.toggle("flip", y < 340);
  }
  function flyToEl(el, done){
    if(!el){ if(done) done(); return; }
    el.scrollIntoView({ behavior: REDUCED ? "auto" : "smooth", block: "center" });
    setTimeout(function(){
      var r = el.getBoundingClientRect();
      var vw = document.documentElement.clientWidth, vh = innerHeight;
      var x, y = r.top + r.height / 2 - BH / 2;
      if(r.right + BW + 16 <= vw) x = r.right + 12;
      else if(r.left - BW - 16 >= 0) x = r.left - BW - 12;
      else { x = r.left + r.width / 2 - BW / 2; y = r.top - BH - 14; if(y < 12) y = r.bottom + 14; }
      x = Math.max(10, Math.min(vw - BW - 10, x));
      y = Math.max(10, Math.min(vh - BH - 10, y));
      root.classList.toggle("flipx", x < vw / 2);
      flying = true; root.classList.add("flying");
      place(x, y, true);
      setTimeout(function(){ flying = false; root.classList.remove("flying"); root.classList.add("pointing"); if(done) done(); }, REDUCED ? 60 : 1180);
    }, REDUCED ? 60 : 420);
  }
  function flyHome(done){
    root.classList.remove("pointing");
    var h = homePos(); flying = true; root.classList.add("flying");
    place(h.x, h.y, true);
    setTimeout(function(){ flying = false; root.classList.remove("flying"); if(done) done(); }, REDUCED ? 60 : 1180);
  }
  function mood(m){
    bot.classList.toggle("happy", m === "happy");
    mouth.setAttribute("d", m === "happy" ? "M50 60 Q60 69 70 60" : m === "think" ? "M56 62 Q60 64 64 62" : "M52 61 Q60 66 68 61");
  }
  function open(){ card.classList.add("open"); badge.style.display = "none"; }
  function close(){ card.classList.remove("open"); clearHL(); root.classList.remove("pointing"); }
  function clearHL(){ if(hl){ hl.classList.remove("ab-hl"); hl = null; } }

  function showTip(){
    mood("idle");
    card.innerHTML = '<button class="x" aria-label="'+t.close+'">×</button><p style="margin:0 0 10px">'+t.tips[PK]+'</p>'
      + '<div class="row"><button class="pri" style="background:linear-gradient(92deg,#1d4ed8,#0284c7 55%,#0891b2);color:#fff;border:none" data-a="guide">'+t.guide+'</button><button data-a="ask">'+t.ask+'</button></div>'
      + '<div class="row" style="margin-top:8px"><a class="mini" href="https://t.me/dallrep" target="_blank" rel="noopener">'+t.community.channel+'</a>'
      + '<a class="mini" href="https://t.me/WildlandsGP" target="_blank" rel="noopener">'+t.community.group+'</a></div>';
    bind(); open();
    clearTimeout(card._t); card._t = setTimeout(function(){ close(); flyHome(); }, 9000);
    card.onpointerdown = function(){ clearTimeout(card._t); card._t = setTimeout(function(){ close(); flyHome(); }, 9000); };
  }
  function showChat(){
    mood("idle");
    card.innerHTML = '<button class="x" aria-label="'+t.close+'">×</button><div class="msgs"></div>'
      + '<div class="row" style="margin-bottom:9px">' + t.chips.map(function(c){ return '<button style="padding:8px 11px;min-height:38px;font-size:12px" data-q="'+c.replace(/"/g,"&quot;")+'">'+c+'</button>'; }).join("") + '</div>'
      + '<div class="askrow"><input placeholder="'+t.ph+'"><button class="pri" style="background:linear-gradient(92deg,#1d4ed8,#0284c7 55%,#0891b2);color:#fff;border:none" data-a="send">'+t.send+'</button></div>';
    bind();
    var msgs = card.querySelector(".msgs");
    msgs.innerHTML = '<div class="msg bot">'+t.hello+'</div>';
    card.querySelectorAll("[data-q]").forEach(function(b){ b.onclick = function(){ ask(b.dataset.q); }; });
    var inp = card.querySelector("input");
    card.querySelector("[data-a=send]").onclick = function(){ ask(inp.value); inp.value=""; };
    inp.onkeydown = function(e){ if(e.key === "Enter"){ ask(inp.value); inp.value=""; } };
    open();
  }
  function ask(q){
    q = (q||"").trim(); if(!q) return;
    var msgs = card.querySelector(".msgs"); if(!msgs) return;
    var me = document.createElement('div'); me.className = 'msg me'; me.textContent = q; msgs.appendChild(me);
    mood("think");
    setTimeout(function(){ var b = document.createElement('div'); b.className = 'msg bot'; b.innerHTML = answer(q); msgs.appendChild(b); msgs.scrollTop = msgs.scrollHeight; mood("happy"); setTimeout(function(){ mood("idle"); }, 1600); }, 450);
    msgs.scrollTop = msgs.scrollHeight;
  }
  function tourStep(i){
    var steps = (t.tour[PK] || t.tour.generic).filter(function(s){ return document.querySelector(s[0]); });
    clearHL();
    if(i >= steps.length){
      tourIdx = -1; hideBar();
      flyHome(function(){
        mood("happy");
        showBar('🎉 '+t.done+'! '+t.tips[PK],
          '<button class="pri" data-a="ask">'+t.ask+'</button><button data-a="guide">'+t.guide+'</button>', 8000);
        bar.querySelector("[data-a=ask]").onclick = function(){ hideBar(); showChat(); };
        bar.querySelector("[data-a=guide]").onclick = function(){ hideBar(); tourStep(0); };
        setTimeout(function(){ mood("idle"); }, 2000);
      });
      return;
    }
    tourIdx = i;
    var el = document.querySelector(steps[i][0]); hl = el;
    card.classList.remove("open"); hideBar();
    flyToEl(el, function(){
      el.classList.add("ab-hl");
      showBar('<b>'+(i+1)+'/'+steps.length+'</b> — '+steps[i][1],
        '<button class="pri" style="background:linear-gradient(92deg,#1d4ed8,#0284c7 55%,#0891b2);color:#fff;border:none" data-a="next">'+(i === steps.length-1 ? t.done : t.next)+'</button><button data-a="skip">'+t.skip+'</button>');
      bar.querySelector("[data-a=next]").onclick = function(){ tourStep(tourIdx + 1); };
      bar.querySelector("[data-a=skip]").onclick = function(){ tourIdx = -1; clearHL(); hideBar(); flyHome(showTip); };
    });
  }
  function bind(){
    var x = card.querySelector(".x"); if(x) x.onclick = function(){ close(); flyHome(); sessionStorage.setItem("abot-dismissed","1"); setTimeout(function(){ root.style.display="none"; }, 400); };
    card.querySelectorAll("[data-a]").forEach(function(b){ b.onclick = function(){
      var a = b.dataset.a;
      if(a === "guide") tourStep(0);
      else if(a === "ask") showChat();
      else if(a === "next") tourStep(tourIdx + 1);
      else if(a === "skip"){ tourIdx = -1; clearHL(); flyHome(showTip); }
    }; });
  }
  bot.addEventListener("click", function(){
    if(bot.dataset.dragged){ delete bot.dataset.dragged; return; }
    if(card.classList.contains("open")){ close(); flyHome(); } else showTip();
  });

  /* ---- click reactions: the robot flies to what the user pressed ---- */
  function reactKind(el){
    var href = (el.getAttribute && (el.getAttribute("href") || "")) || "";
    var txt = (el.textContent || "").toLowerCase();
    if(href.indexOf("t.me") >= 0) return "telegram";
    if(href.indexOf("issues") >= 0) return "issues";
    if(href.indexOf("download") >= 0) return "download";
    if(href.indexOf("faq") >= 0) return "faq";
    if(el.classList && el.classList.contains("runbtn")) return "check";
    if(txt.indexOf("start the check") >= 0 || txt.indexOf("شروع بررسی") >= 0 || txt.indexOf("начать проверку") >= 0) return "check";
    return null;
  }
  document.addEventListener("click", function(e){
    if(tourIdx >= 0 || flying) return;
    if(root.contains(e.target)) return;
    var el = e.target.closest ? e.target.closest("a,button,[role=button]") : null;
    if(!el) return;
    var kind = reactKind(el);
    if(!kind) return;
    var now = Date.now(); if(now - lastReact < 2500) return; lastReact = now;
    flyToEl(el, function(){
      mood("happy");
      showBar(t.react[kind],
        '<button class="pri" style="background:linear-gradient(92deg,#1d4ed8,#0284c7 55%,#0891b2);color:#fff;border:none" data-a="guide">'+t.guide+'</button><button data-a="ask">'+t.ask+'</button><button data-a="home">'+t.home+'</button>', 9000);
      bar.querySelector("[data-a=guide]").onclick = function(){ hideBar(); tourStep(0); };
      bar.querySelector("[data-a=ask]").onclick = function(){ hideBar(); flyHome(showChat); };
      bar.querySelector("[data-a=home]").onclick = function(){ hideBar(); flyHome(); };
      if(kind === "check"){
        var ring = document.querySelector(".scorebox");
        setTimeout(function(){ flyToEl(ring, function(){ mood("think"); }); }, 1600);
        var iv = setInterval(function(){
          var v = document.querySelector(".verdict");
          if(v && /pass|Almost|Not yet|قبول|نزدیک|هنوز|проходите|Почти|Пока/.test(v.textContent)){
            clearInterval(iv); mood("happy");
            setTimeout(function(){ mood("idle"); }, 2400);
          }
        }, 700);
        setTimeout(function(){ clearInterval(iv); }, 30000);
      }
      setTimeout(function(){ mood("idle"); }, 2200);
    });
  }, true);

  /* ---- living companion: drag & throw physics, roaming, sleep, park ---- */
  var say = root.querySelector(".say");
  var parkBtn = document.createElement("button"); parkBtn.id = "ab-park"; parkBtn.textContent = t.park;
  document.body.appendChild(parkBtn);
  var parked = REDUCED, drag = null, vel = { x: 0, y: 0 }, lastAct = Date.now(), roamTarget = null, sayTimer = null;
  if(parked) parkBtn.textContent = t.release;
  if(sessionStorage.getItem("abot-dismissed")){ root.style.display = "none"; parkBtn.textContent = "🤖 " + t.release; parkBtn.style.opacity = "1"; }
  function talk(text, moodName){
    if(!text) return;
    say.textContent = text; root.classList.add("talk");
    if(moodName) mood(moodName);
    clearTimeout(sayTimer);
    sayTimer = setTimeout(function(){ root.classList.remove("talk"); }, 2400);
  }
  root.querySelector(".hidebtn").addEventListener("click", function(e){
    e.stopPropagation(); close();
    root.style.display = "none"; sessionStorage.setItem("abot-dismissed","1"); parkBtn.textContent = "🤖 " + t.release; parkBtn.style.opacity = "1";
  });
  parkBtn.addEventListener("click", function(){
    if(root.style.display === "none"){ root.style.display = ""; sessionStorage.removeItem("abot-dismissed"); parkBtn.style.opacity = ""; lastAct = Date.now(); talk(t.wake, "happy"); }
    parked = !parked; parkBtn.textContent = parked ? t.release : t.park;
    if(parked){ roamTarget = null; vel = { x: 0, y: 0 }; }
    else { lastAct = Date.now(); talk(t.wake, "happy"); }
  });
  bot.addEventListener("pointerdown", function(e){
    drag = { sx: e.clientX - pos.x, sy: e.clientY - pos.y, px: e.clientX, py: e.clientY, moved: false };
    vel = { x: 0, y: 0 }; lastAct = Date.now();
    root.classList.remove("sleepy");
    bot.setPointerCapture(e.pointerId);
  });
  bot.addEventListener("pointermove", function(e){
    if(!drag) return;
    vel.x = e.clientX - drag.px; vel.y = e.clientY - drag.py;
    drag.px = e.clientX; drag.py = e.clientY;
    if(Math.abs(vel.x) + Math.abs(vel.y) > 2) drag.moved = true;
    lastAct = Date.now();
    place(e.clientX - drag.sx, e.clientY - drag.sy, false);
  });
  bot.addEventListener("pointerup", function(){
    if(!drag) return;
    var wasDrag = drag.moved; drag = null;
    if(wasDrag){ bot.dataset.dragged = "1";
      var speed = Math.hypot(vel.x, vel.y);
      talk(speed > 26 ? t.dizzy : t.whee, "happy");
      if(speed > 26){ root.classList.add("dizzy"); setTimeout(function(){ root.classList.remove("dizzy"); }, 1600); }
      lastAct = Date.now();
    }
  });
  function physics(){
    if(!drag && !flying && tourIdx < 0){
      var vw = document.documentElement.clientWidth, vh = innerHeight;
      var nx = pos.x + vel.x, ny = pos.y + vel.y;
      if(nx < 4 || nx > vw - BW - 4){ vel.x *= -0.72; nx = Math.max(4, Math.min(vw - BW - 4, nx)); }
      if(ny < 4 || ny > vh - BH - 4){ vel.y *= -0.72; ny = Math.max(4, Math.min(vh - BH - 4, ny)); }
      vel.x *= 0.94; vel.y *= 0.94;
      if(Math.abs(vel.x) < 0.05) vel.x = 0;
      if(Math.abs(vel.y) < 0.05) vel.y = 0;
      if(vel.x || vel.y) place(nx, ny, false);
      else if(!parked && roamTarget){
        var dx = roamTarget.x - pos.x, dy = roamTarget.y - pos.y;
        if(Math.hypot(dx, dy) < 6) roamTarget = null;
        else place(pos.x + dx * 0.012, pos.y + dy * 0.012, false);
      }
    }
    requestAnimationFrame(physics);
  }
  if(!REDUCED) requestAnimationFrame(physics);
  setInterval(function(){
    if(parked || drag || flying || tourIdx >= 0 || card.classList.contains("open")) return;
    if(Date.now() - lastAct > 15000){ root.classList.add("sleepy"); talk(t.sleep); return; }
    root.classList.remove("sleepy");
    var vw = document.documentElement.clientWidth, vh = innerHeight;
    roamTarget = { x: 20 + Math.random() * Math.max(40, vw - BW - 40), y: vh * 0.35 + Math.random() * (vh * 0.55) };
    if(Math.random() < 0.15) talk(t.roam[Math.floor(Math.random() * t.roam.length)]);
  }, 11000);
  document.addEventListener("pointerdown", function(){ lastAct = Date.now(); root.classList.remove("sleepy"); }, { passive: true });

  /* eyes follow the cursor */
  if(!REDUCED) document.addEventListener("mousemove", function(e){
    var cx = pos.x + BW/2, cy = pos.y + BH/2;
    var dx = Math.max(-3, Math.min(3, (e.clientX - cx) / 60)), dy = Math.max(-2, Math.min(2, (e.clientY - cy) / 60));
    pupils.setAttribute("transform", "translate("+dx+","+dy+")");
  }, { passive:true });
  addEventListener("resize", function(){ if(tourIdx < 0 && !flying){ var h = homePos(); place(h.x, h.y, false); } });

  var h = homePos(); place(h.x, h.y, false);
  /* no auto-open: the card appears only when the user taps the robot */
  var nudged = false;
  document.addEventListener("scroll", function(){
    if(nudged) return;
    var d = document.documentElement;
    if(d.scrollTop + innerHeight > d.scrollHeight * 0.75){ nudged = true;
      if(!card.classList.contains("open")){ badge.style.display = ""; mood("happy"); setTimeout(function(){ mood("idle"); }, 1800); } }
  }, { passive:true });
}
if(document.readyState === "loading") document.addEventListener("DOMContentLoaded", init); else init();
})();
