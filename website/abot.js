/* A-bot v5 — quiet docked assistant icon for Antigravity Cleaner.
   Stays quietly docked in the bottom corner with no auto-popups, no badges,
   no flying over content, and no notification bars. Opens only on click. */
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
   community:{ title:"Community", channel:"📣 Telegram channel", group:"💬 Telegram group", report:"🐞 Send a report in the group", note:"Reports are welcome in the group: press Report in Cleaner, then share it there — we read every one." } },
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
   community:{ title:"کامیونیتی", channel:"📣 کانال تلگرام", group:"💬 گروه تلگرام", report:"🐞 گزارش را در گروه بفرستید", note:"گزارش‌ها در گروه خوانده می‌شوند: در Cleaner دکمهٔ Report را بزنید و خروجی را همان‌جا بفرستید." } },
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
   community:{ title:"Сообщество", channel:"📣 Telegram-канал", group:"💬 Telegram-группа", report:"🐞 Отправить отчёт в группу", note:"Отчёты принимаются в группе: нажмите Report в Cleaner и поделитесь там — мы читаем каждый." } }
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
 { k:["bug","error","report","مشکل","ошибк"], a:"Run <b>ag-cleaner doctor</b>, then press <b>Report</b> in Cleaner and share it in our <a href='https://t.me/+xrp4pBLp6DpiOGI0'>Telegram group</a> (reports are welcome there) or a <a href='https://github.com/dalroot/antigravity-cleaner/issues'>GitHub issue</a>." },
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
+ "#abot{position:fixed;bottom:18px;"+(RTL?"left:18px":"right:18px")+";z-index:9999;font-family:Vazirmatn,Inter,system-ui,sans-serif;direction:"+(RTL?"rtl":"ltr")+"}"
+ "#abot .bot{width:56px;height:56px;cursor:pointer;display:block;filter:drop-shadow(0 8px 18px rgba(0,0,0,.32));animation:ab-bob 3.6s ease-in-out infinite;transition:transform .2s}"
+ "#abot .bot:hover{transform:scale(1.06)}"
+ "@keyframes ab-bob{0%,100%{transform:translateY(0)}50%{transform:translateY(-4px)}}"
+ "#abot .eye{transform-origin:center;animation:ab-blink 4.6s infinite}"
+ "@keyframes ab-blink{0%,92%,100%{transform:scaleY(1)}95%{transform:scaleY(.08)}}"
+ "#abot .arm{transform-origin:18px 62px;animation:ab-wave 3.2s ease-in-out infinite}"
+ "@keyframes ab-wave{0%,100%{transform:rotate(0)}50%{transform:rotate(-12deg)}}"
+ "#abot .happy{animation:ab-hop .55s ease-in-out 2}"
+ "@keyframes ab-hop{0%,100%{transform:translateY(0)}40%{transform:translateY(-10px) rotate(-2deg)}}"
+ "#abot .ant{animation:ab-pulse 2s infinite}"
+ "@keyframes ab-pulse{0%,100%{opacity:1}50%{opacity:.35}}"
+ "#abot .card{position:absolute;bottom:68px;"+(RTL?"left:0":"right:0")+";width:min(320px,88vw);max-height:min(68vh,480px);overflow-y:auto;border-radius:20px;padding:15px;padding-inline-end:44px;"
+ "background:rgba(24,27,38,.96);color:#f2f4fa;border:1px solid rgba(255,255,255,.16);backdrop-filter:blur(20px) saturate(160%);"
+ "box-shadow:0 20px 50px rgba(0,0,0,.45),inset 0 1px 0 rgba(255,255,255,.18);opacity:0;transform:translateY(8px) scale(.97);pointer-events:none;transition:opacity .22s,transform .22s}"
+ "html[data-theme='light'] #abot .card{background:rgba(255,255,255,.97);color:#171a24;border-color:rgba(23,26,36,.12)}"
+ "#abot .card.open{opacity:1;transform:none;pointer-events:auto}"
+ "#abot .card p{font-size:13px;line-height:1.65;margin:0 0 10px}"
+ "#abot .card a{color:#38bdf8;text-decoration:none}"
+ "#abot .row{display:flex;gap:7px;flex-wrap:wrap}"
+ "#abot button{font:inherit;font-size:12px;font-weight:700;border-radius:999px;padding:8px 13px;min-height:36px;cursor:pointer;border:1px solid rgba(255,255,255,.2);background:rgba(255,255,255,.08);color:inherit}"
+ "html[data-theme='light'] #abot button{border-color:rgba(23,26,36,.15);background:rgba(23,26,36,.05)}"
+ "#abot button.pri{border:none;color:#fff;background:linear-gradient(92deg,#1d4ed8,#0284c7 55%,#0891b2)}"
+ "#abot .x{position:absolute;top:8px;"+(RTL?"left":"right")+":8px;width:30px;height:30px;min-height:30px;padding:0;border-radius:50%;line-height:1}"
+ "#abot .msgs{display:grid;gap:8px;max-height:220px;overflow-y:auto;margin-bottom:10px}"
+ "#abot .msg{max-width:88%;border-radius:14px;padding:9px 12px;font-size:12.5px;line-height:1.6}"
+ "#abot .msg.bot{background:rgba(255,255,255,.09);border:1px solid rgba(255,255,255,.14);justify-self:start}"
+ "html[data-theme='light'] #abot .msg.bot{background:rgba(23,26,36,.05);border-color:rgba(23,26,36,.1)}"
+ "#abot .msg.me{background:linear-gradient(120deg,#1d4ed8,#0ea5e9);color:#fff;justify-self:end}"
+ "#abot .askrow{display:flex;gap:7px}"
+ "#abot input{flex:1;background:rgba(255,255,255,.08);border:1px solid rgba(255,255,255,.18);border-radius:12px;padding:9px 11px;color:inherit;font-size:12.5px;outline:none;min-width:0}"
+ "html[data-theme='light'] #abot input{background:rgba(23,26,36,.04);border-color:rgba(23,26,36,.15)}"
+ (REDUCED ? "#abot .bot,#abot .eye,#abot .arm,#abot .ant{animation:none !important}" : "");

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
  var style = document.createElement("style"); style.textContent = css; document.head.appendChild(style);
  var root = document.createElement("div"); root.id = "abot";
  root.innerHTML = svg + '<div class="card" role="dialog" aria-label="A-bot"></div>';
  document.body.appendChild(root);
  var bot = root.querySelector(".bot"), card = root.querySelector(".card");
  var mouth = root.querySelector(".mouth"), pupils = root.querySelector(".pupils");

  function mood(m){
    bot.classList.toggle("happy", m === "happy");
    mouth.setAttribute("d", m === "happy" ? "M50 60 Q60 69 70 60" : m === "think" ? "M56 62 Q60 64 64 62" : "M52 61 Q60 66 68 61");
  }
  function open(){ card.classList.add("open"); }
  function close(){ card.classList.remove("open"); }

  function showChat(){
    mood("idle");
    card.innerHTML = '<button class="x" aria-label="'+t.close+'">×</button><div class="msgs"></div>'
      + '<div class="row" style="margin-bottom:9px">' + t.chips.map(function(c){ return '<button data-q="'+c.replace(/"/g,"&quot;")+'">'+c+'</button>'; }).join("") + '</div>'
      + '<div class="askrow"><input placeholder="'+t.ph+'"><button class="pri" data-a="send">'+t.send+'</button></div>';
    var x = card.querySelector(".x");
    if(x) x.onclick = close;
    var msgs = card.querySelector(".msgs");
    msgs.innerHTML = '<div class="msg bot">'+t.tips[PK]+'</div>';
    card.querySelectorAll("[data-q]").forEach(function(b){ b.onclick = function(){ ask(b.dataset.q); }; });
    var inp = card.querySelector("input");
    card.querySelector("[data-a=send]").onclick = function(){ ask(inp.value); inp.value=""; };
    inp.onkeydown = function(e){ if(e.key === "Enter"){ ask(inp.value); inp.value=""; } };
    open();
  }
  function ask(q){
    q = (q||"").trim(); if(!q) return;
    var msgs = card.querySelector(".msgs"); if(!msgs) return;
    msgs.innerHTML += '<div class="msg me"></div>'; msgs.lastChild.textContent = q;
    mood("think");
    setTimeout(function(){ msgs.innerHTML += '<div class="msg bot">'+answer(q)+'</div>'; msgs.scrollTop = msgs.scrollHeight; mood("happy"); setTimeout(function(){ mood("idle"); }, 1400); }, 350);
    msgs.scrollTop = msgs.scrollHeight;
  }

  bot.addEventListener("click", function(){
    if(card.classList.contains("open")) close(); else showChat();
  });
  document.addEventListener("keydown", function(e){ if(e.key === "Escape" && card.classList.contains("open")) close(); });

  /* eyes subtly follow the cursor */
  if(!REDUCED) document.addEventListener("mousemove", function(e){
    var r = bot.getBoundingClientRect();
    var cx = r.left + r.width/2, cy = r.top + r.height/2;
    var dx = Math.max(-3, Math.min(3, (e.clientX - cx) / 70)), dy = Math.max(-2, Math.min(2, (e.clientY - cy) / 70));
    pupils.setAttribute("transform", "translate("+dx+","+dy+")");
  }, { passive:true });
}
if(document.readyState === "loading") document.addEventListener("DOMContentLoaded", init); else init();
})();
