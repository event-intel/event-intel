(async () => {
if (!Backend.session()) { location.replace('login.html'); return; }
window.addEventListener('alfa:unauthorized', () => location.replace('login.html'));
const $=s=>document.querySelector(s);const page=document.body.dataset.page;
const esc=t=>String(t).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const formatRevenue=v=>!isFinite(v)?'':v>=1e12?(v/1e12).toFixed(1).replace('.',',')+' трлн':v>=1e9?(v/1e9).toFixed(1).replace('.',',')+' млрд':v>=1e6?Math.round(v/1e6)+' млн':String(Math.round(v));
const icon=(name)=>{const paths={star:'M12 3l2.8 5.7 6.2.9-4.5 4.4 1.1 6.2-5.6-3-5.6 3 1.1-6.2L3 9.6l6.2-.9z',home:'M3 11l9-8 9 8M5 10v11h5v-7h4v7h5V10',file:'M14 3H5v18h14V8zM14 3v6h5M9 13h6M9 17h4',plus:'M12 5v14M5 12h14',chat:'M21 11a9 9 0 01-9 9H4l-2 2v-11a9 9 0 1119 0zM7 9h9M7 13h6',grid:'M4 4h5v5H4zM15 4h5v5h-5zM4 15h5v5H4zM15 15h5v5h-5z',card:'M3 5h18v14H3zM3 10h18M6 15h5',clock:'M3 12a9 9 0 119 9M3 5v7h7M12 7v5l3 2',users:'M16 21v-3a4 4 0 00-4-4H6a4 4 0 00-4 4v3M9 3a4 4 0 110 8 4 4 0 010-8M17 4a4 4 0 010 8M22 21v-3a4 4 0 00-3-4',gear:'M12 3l2 3 4-1 1 4 3 3-3 2-1 4-4-1-2 4-2-4-4 1-1-4-3-2 3-3 1-4 4 1zM12 9a3 3 0 100 6 3 3 0 000-6',cup:'M6 3h12v8a6 6 0 01-12 0zM6 5H3v4a4 4 0 004 4M18 5h3v4a4 4 0 01-4 4M12 17v4M8 21h8'};return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${paths[name]||paths.file}"/></svg>`};
const parseIfJson=v=>{if(!v)return null;if(typeof v==='object')return v;if(typeof v==='string'){const t=v.trim();if((t.startsWith('[')&&t.endsWith(']'))||(t.startsWith('{')&&t.endsWith('}'))){try{return JSON.parse(t)}catch{return v}}return v}return v};
function renderInline(str){
 let s=esc(str);
 s=s.replace(/`([^`]+)`/g,'<code class="md-code">$1</code>');
 s=s.replace(/\*\*(.+?)\*\*/g,'<strong>$1</strong>');
 s=s.replace(/__(.+?)__/g,'<strong>$1</strong>');
 s=s.replace(/(?<!\*)\*([^\*\s][^\*]*?)\*(?!\*)/g,'<em>$1</em>');
 s=s.replace(/(^|[\s(])_([^_\s][^_]*?)_([)\s.,!?:;]|$)/g,'$1<em>$2</em>$3');
 s=s.replace(/\[([^\]]+)\]\((https?:\/\/[^\s\)]+)\)/g,'<a href="$2" target="_blank" rel="noopener noreferrer" class="md-link">$1 ↗</a>');
 return s;
}
function stripThinkingFromText(text){
 if(!text)return '';
 let s=String(text).trim();
 s=s.replace(/<think>[\s\S]*?(?:<\/think>|$)/gi,'').trim();
 s=s.replace(/<thought>[\s\S]*?(?:<\/thought>|$)/gi,'').trim();
 if(/^\s*(?:\*Wait|[(\[]?(?:Self-Correction|Check constraints|Thinking process|Verification|Draft)|Structure:)/i.test(s)){
  const match=s.match(/\n(?=(?:#{1,4}\s+|[\*\-]\s+|[0-9]+\.\s+|[А-ЯЁ]))(?=[^\n]*[А-ЯЁа-яё])/);
  if(match&&s.slice(match.index).trim().length>50){
   s=s.slice(match.index).trim();
  }
 }
 s=s.replace(/^\s*\(Done\.?\)\s*\n?/i,'').trim();
 s=s.replace(/^\s*\[Output matches.*?\][^\n]*\n?/i,'').trim();
 s=s.replace(/^\s*Output generation\.?\s*\n?/i,'').trim();
 s=s.replace(/^\s*I will generate it now\.?\s*\n?/i,'').trim();
 s=s.replace(/^\s*Proceeds\.?\s*\n?/i,'').trim();
 s=s.replace(/^\s*(?:Ответ|Финальный ответ):\s*\n?/i,'').trim();
 return s;
}
function isTableRow(line){
 const t=line.trim();
 return t.startsWith('|')&&t.endsWith('|')&&t.includes('|');
}
function isTableSeparator(line){
 const t=line.trim();
 return /^\|(?:\s*:?-+:?\s*\|)+$/.test(t);
}
function parseCells(row){
 return row.trim().slice(1,-1).split('|').map(c=>c.trim());
}
function renderMarkdown(md){
 if(!md)return '';
 const cleanMd=stripThinkingFromText(md);
 const lines=cleanMd.replace(/\r\n/g,'\n').split('\n');
 const html=[];
 let inCode=false,codeLang='',codeLines=[],listType=null,listItems=[],tableLines=[];
 function flushList(){
  if(!listType)return;
  const tag=listType==='ol'?'ol':'ul';
  const items=listItems.map(it=>`<li>${renderInline(it)}</li>`).join('');
  html.push(`<${tag} class="md-${tag}">${items}</${tag}>`);
  listType=null;listItems=[];
 }
 function flushTable(){
  if(tableLines.length===0)return;
  const rows=[];
  let header=null;
  for(const line of tableLines){
   if(isTableSeparator(line))continue;
   const cells=parseCells(line);
   if(!header){header=cells;}else{rows.push(cells);}
  }
  tableLines=[];
  if(!header)return;
  const ths=header.map(c=>`<th>${renderInline(c)}</th>`).join('');
  const tbody=rows.map(r=>`<tr>${r.map(c=>`<td>${renderInline(c)}</td>`).join('')}</tr>`).join('');
  html.push(`<div class="md-table-wrap"><table class="md-table"><thead><tr>${ths}</tr></thead><tbody>${tbody}</tbody></table></div>`);
 }
 for(let i=0;i<lines.length;i++){
  const raw=lines[i],trimmed=raw.trim();
  if(trimmed.startsWith('```')){
   if(inCode){
    html.push(`<pre class="md-codeblock"><code class="language-${esc(codeLang)}">${esc(codeLines.join('\n'))}</code></pre>`);
    inCode=false;codeLines=[];codeLang='';
   }else{
    flushList();flushTable();inCode=true;codeLang=trimmed.slice(3).trim();
   }
   continue;
  }
  if(inCode){codeLines.push(raw);continue;}
  if(isTableRow(trimmed)){
   flushList();
   tableLines.push(trimmed);
   continue;
  }else if(tableLines.length>0){
   if(!trimmed){
    let nextIsTable=false;
    for(let j=i+1;j<lines.length;j++){
     const nextTrim=lines[j].trim();
     if(!nextTrim)continue;
     if(isTableRow(nextTrim))nextIsTable=true;
     break;
    }
    if(nextIsTable)continue;
   }
   flushTable();
  }
  if(!trimmed){flushList();continue;}
  const headerMatch=trimmed.match(/^(#{1,6})\s+(.+)$/);
  if(headerMatch){flushList();const level=Math.min(headerMatch[1].length,4);html.push(`<h${level} class="md-h${level}">${renderInline(headerMatch[2])}</h${level}>`);continue;}
  const emojiHeaderMatch=trimmed.match(/^([🔹🔸📌💡⚠️⚡📋🎯🏦])\s*(.+)$/);
  if(emojiHeaderMatch&&trimmed.length<=90&&!/[.!?]$/.test(trimmed)){
   flushList();
   html.push(`<h3 class="md-h3">${emojiHeaderMatch[1]} ${renderInline(emojiHeaderMatch[2])}</h3>`);
   continue;
  }
  const bqMatch=trimmed.match(/^>\s*(.+)$/);
  if(bqMatch){flushList();html.push(`<blockquote class="md-quote">${renderInline(bqMatch[1])}</blockquote>`);continue;}
  const ulMatch=trimmed.match(/^[-*•]\s+(.+)$/);
  if(ulMatch){if(listType&&listType!=='ul')flushList();listType='ul';listItems.push(ulMatch[1]);continue;}
  const olMatch=trimmed.match(/^(\d+)[.)]\s+(.+)$/);
  if(olMatch){if(listType&&listType!=='ol')flushList();listType='ol';listItems.push(olMatch[2]);continue;}
  flushList();
  html.push(`<p class="md-p">${renderInline(trimmed)}</p>`);
 }
 if(inCode)html.push(`<pre class="md-codeblock"><code class="language-${esc(codeLang)}">${esc(codeLines.join('\n'))}</code></pre>`);
 flushList();
 flushTable();
 return html.join('\n');
}
function formatDetailedInsightMarkdown(ins){
 if(!ins)return '';
 const lines=[];
 lines.push(`## ${ins.title||'Персональный инсайт'}`);
 if(ins.relevance_score!==undefined&&ins.relevance_score!==null){
  const scorePct=Math.round(Number(ins.relevance_score)*100);
  lines.push(`**Релевантность для вашего бизнеса:** ${scorePct}%`);
 }
 lines.push('');
 if(ins.event_facts){lines.push(`### 📋 Факты события`,ins.event_facts,'');}
 else if(ins.summary){lines.push(`### 📋 Краткая суть`,ins.summary,'');}
 if(ins.relevance_reason){lines.push(`### 🎯 Почему это важно для вашей компании`,ins.relevance_reason,'');}
 if(ins.potential_risks){lines.push(`### ⚠️ Потенциальные риски`,ins.potential_risks,'');}
 if(ins.potential_opportunities){lines.push(`### 💡 Возможности для бизнеса`,ins.potential_opportunities,'');}
 if(ins.alfa_bank_position){lines.push(`### 🏦 Позиция экспертов Альфа-Банка`,ins.alfa_bank_position,'');}
 const actions=parseIfJson(ins.recommended_actions);
 if(Array.isArray(actions)&&actions.length>0){
  lines.push(`### ⚡ Рекомендуемые шаги и действия`);
  actions.forEach((act,idx)=>{
   const text=typeof act==='string'?act:(act.action||act.text||act.title||JSON.stringify(act));
   lines.push(`${idx+1}. ${text}`);
  });
  lines.push('');
 }else if(typeof actions==='string'&&actions.trim()){
  lines.push(`### ⚡ Рекомендуемые шаги и действия`,actions,'');
 }
 const offers=parseIfJson(ins.bank_product_offers);
 if(Array.isArray(offers)&&offers.length>0){
  lines.push(`### 💼 Предложения и продукты Альфа-Банка`);
  offers.forEach(off=>{
   if(typeof off==='object'&&off!==null){
    const name=off.product_name||off.name||off.title||'Банковский продукт';
    const benefit=off.benefit||off.description||'';
    lines.push(`* **${name}**${benefit?`: ${benefit}`:''}`);
   }else{lines.push(`* ${off}`);}
  });
  lines.push('');
 }
 const sources=parseIfJson(ins.sources_grounding);
 if(Array.isArray(sources)&&sources.length>0){
  lines.push(`### 🔗 Источники и аналитические материалы`);
  sources.forEach(src=>{
   if(typeof src==='object'&&src!==null){
    const name=src.source_name||src.title||'Материал аналитики';
    const url=src.url||'';
    const proof=src.relevance_proof||src.quote||'';
    const link=url?`[${name}](${url})`:`**${name}**`;
    lines.push(`* ${link}${proof?` — _${proof}_`:''}`);
   }else{lines.push(`* ${src}`);}
  });
  lines.push('');
 }
 return lines.join('\n');
}
let selectedCompany;
try { selectedCompany = await CompanyContext.load(); } catch (error) {
 document.querySelector('#app').innerHTML = `<div class="pagehead"><h1>Не удалось открыть компанию</h1></div><p>${esc(error.message||'Вернитесь к списку компаний и повторите выбор.')}</p><a class="btn" href="index.html">Мои компании</a>`;
 return;
}
const navs=[['Заявки','file'],['Новый платёж','plus'],['Лента операций','card'],['Платежи в работе','clock'],['Импорт реестров','file'],['Выписка','file'],['Счета','card'],['Контрагенты','users'],['Справки','file'],['Счета на оплату','file'],['Карты','card']];
$('#shell').innerHTML=`<header class="topbar"><a class="brand" href="home.html"><span class="logo">А</span>Альфа-Бизнес</a><div class="topright"><span>✉</span><span>♧</span><div class="company"><div class="company-picker"><button class="company-toggle" id="companyToggle" type="button" aria-expanded="false" aria-controls="companyMenu"><span class="company-name" id="selectedCompanyName">${esc(selectedCompany?.name || 'Мои компании')}</span><span style="margin-left:4px;font-size:9px;opacity:.7">▼</span></button><div class="company-menu" id="companyMenu" hidden><div class="company-menu-title">Выберите компанию</div><div id="companyOptions" aria-live="polite"></div><a class="company-add" href="add-company.html">＋ Добавить компанию</a></div></div></div><span class="boss">◉ &nbsp; Альфа Босс</span></div></header><aside class="sidebar"><a class="nav all" href="home.html">${icon('grid')}<span>Все сервисы</span></a>${navs.map(([t,i],n)=>`<a class="nav" href="home.html" data-demo="${t}">${icon(i)}<span>${t}</span>${n===0?'<b class="new">НОВОЕ</b>':''}</a>`).join('')}<a class="nav proc" href="home.html" data-demo="Госзакупки">${icon('cup')}<span>Госзакупки</span></a>${page!=='original'?`<a class="nav ${page==='news'||page==='chat'?'active':''}" href="news.html">${icon('star')}<span>Новостная лента</span></a>`:''}<a class="nav settings" href="index.html">${icon('gear')}<span>Настроить меню</span></a></aside>`;
if(selectedCompany) { $('#selectedCompanyName').textContent = selectedCompany.name; $('#selectedCompanyName').title = selectedCompany.name; }
/* Локальный индекс чатов для панели «Последние чаты»:
   храним только активные чаты (с сообщениями), исключаем дубликаты. */
const chatsKey='alfa-chats:'+encodeURIComponent(Backend.session().user.id);
let chats=[];try{chats=JSON.parse(localStorage.getItem(chatsKey)||'[]');if(!Array.isArray(chats))chats=[]}catch{}
const seenInit = new Set();
chats = chats.filter(c => {
 if(!c || !c.insightId || !c.companyId) return false;
 if(c.hasMessages === false) return false;
 const normTitle = (c.title || '').toLowerCase().trim();
 const key = c.companyId + ':' + (normTitle || c.insightId);
 if(seenInit.has(key)) return false;
 seenInit.add(key);
 return true;
});
try{localStorage.setItem(chatsKey,JSON.stringify(chats))}catch{}
const serverChats=()=>{
 const currentCompanyId = CompanyContext.current?.id;
 if(!currentCompanyId) return [];
 const seen = new Set();
 return chats.filter(c => {
  if(!c.insightId || c.companyId !== currentCompanyId) return false;
  if(c.hasMessages === false) return false;
  const normTitle = (c.title || '').toLowerCase().trim();
  const key = normTitle || c.insightId;
  if(seen.has(key)) return false;
  seen.add(key);
  return true;
 });
};
const save=()=>{try{localStorage.setItem(chatsKey,JSON.stringify(chats))}catch{}};
const footer=`<footer class="pagefooter"><span>Альфа-Бизнес · Event-Intel</span><a href="index.html">Исходный макет ↗</a></footer>`;
function chatButton(){return `<button class="btn" id="chatsButton">${icon('chat')}Чаты <span style="color:#999">${serverChats().length}</span></button>`}
if(page==='original'||page==='home'){$('#app').innerHTML=`<div class="actions"><button class="btn" data-demo="Скачать выписку">${icon('file')}Скачать выписку</button><button class="btn" data-demo="Импорт платежей">${icon('file')}Импорт платежей</button><button class="btn" data-demo="Создать платёж">${icon('plus')}Создать платёж</button><button class="btn gray" data-demo="Ещё">Ещё</button></div><section class="balance"><div class="balance-grid"><div class="balance-card"><h1 class="total">2 524 550 000,00 RUB</h1><div class="muted">↳ 10 800 570 344,95 RUB с овердрафтом</div><div class="currency">4 000,00 CNY &nbsp; · &nbsp; 40 000,00 KZT &nbsp; · &nbsp; <span class="square" style="padding:3px 6px">+5</span></div><div class="credit"><span style="color:#00c965">⊕</span> Переводите себе бесплатно &nbsp;<strong>5 000 000 ₽</strong> &nbsp;<b class="approved">ОДОБРЕНО</b></div><div class="accounts"><span class="square">▣</span><div>Счета<small>8 в рублях, 2 в валюте</small></div><div class="second"><span class="square">＋</span><div>Заказать<br>бизнес-карту</div></div></div></div><div class="balance-card work"><h4>Дела в работе</h4>${['Подписать и отправить','В работе у банка','Отклонённые','Черновики','Оплатить','Доработать','Принять предложение'].map((t,i)=>`<div class="workline"><span>${t}</span><b class="count ${i>2?'gray':''}">${[1,7,4,1,1,0,3][i]}</b></div>`).join('')}</div><div class="promo"><img src="assets/card-promo.jpg" alt="Умная карта для всех. Кешбэк, бонусы и удобные платежи"></div></div><div class="balance-foot"><span>Реквизиты</span><span>Тариф</span></div></section><div class="tabs"><span class="selected">Сводка</span><span>Счета на главной</span><span>Мультибанк</span><span>Металлы</span><span class="eye">◉ &nbsp; ⚙</span></div><section class="summary"><div class="panel"><h4>Активные заявки &nbsp; <small>9</small><span style="float:right">›</span></h4><div class="application">Лизинг<span class="amount">75 000 ₽ <span class="status">НА ПОДПИСЬ</span></span><small>09.04.2026 <span style="float:right">2 из 5 ◌</span></small></div><div class="application">Факторинг<span class="amount">120 000 ₽</span><small>08.04.2026</small></div></div><div class="panel"><h4>Индикатор риска <span style="float:right">›</span></h4><div class="risk"><span style="color:#00bb65">♧</span><strong>Низкий риск</strong><small>Действия компании</small></div></div><div class="adtiles"><div class="tile">Как получить деньги<br>на бизнес<b>↗</b></div><div class="tile"><b>АЛЬФА–<br>САММИТ</b></div></div></section>${footer}<button class="floathelp" aria-label="Открыть новостную ленту" onclick="location.href='news.html?companyId='+encodeURIComponent(CompanyContext.current.id)">☏</button>`}
if(page==='news'){
 const chips=[['Все новости',null],['Развитие бизнеса',/развит|бизнес|масштаб|расшир/i],['Налоги',/налог/i],['Финансы',/финанс|ставк|кредит|облигац|валют|денежн|факторинг/i],['Госзакупки',/закуп|тендер|гос/i]];
 const isNewCompany=new URLSearchParams(location.search).get('companyAdded')==='1';
 const welcomeBanner=isNewCompany?`<div class="company-welcome-banner" id="companyAddedBanner"><div style="display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:10px"><div><strong>Компания «${esc(CompanyContext.current?.name || '')}» успешно подключена!</strong><div style="font-size:13px;opacity:.9;margin-top:2px">Сформируйте для неё персональную ленту инсайтов от AI-агента на основе официальной статистики Альфа-Банка.</div></div><button class="btn red" id="bannerGenerateBtn" type="button" style="color:#fff;white-space:nowrap;padding:8px 16px;font-size:13px">✦ Сгенерировать ленту</button></div></div>`:'';
  $('#app').innerHTML=`<div class="pagehead"><div><div class="eyebrow">Бизнес в фокусе</div><h1>Новостная лента</h1><p>Персональные инсайты для вашей компании. Без лишнего.</p></div><div class="headbuttons"><a href="home.html" class="btn">${icon('home')}На главную</a><button class="btn" id="generateFeedBtn" type="button" title="Сгенерировать персональную ленту инсайтов"><span style="color:#ef3124;font-size:15px">✦</span><span>Сгенерировать инсайты</span></button>${chatButton()}</div></div>${welcomeBanner}<section class="newshero"><div><div class="eyebrow">Идеи, которые двигают вперёд</div><h2>Ваш бизнес.<br>На шаг впереди.</h2><p>Инсайты от AI-агента Event-Intel: что произошло,<br>почему это важно для вас и что делать дальше.</p><p class="heroprofile" id="companyProfileLine"></p></div><div class="orb">✦</div></section><div class="filterbar">${chips.map(([t],i)=>`<button class="chip ${!i?'selected':''}" data-filter="${t}">${t}</button>`).join('')}<input class="search" type="search" placeholder="Поиск по инсайтам (запрос к AI-агенту)" aria-label="Поиск по инсайтам"></div><section class="newsgrid" id="newsgrid" aria-live="polite"></section><div class="morewrap" id="morewrap"></div>${footer}`;
 let filter='Все новости', query='', items=[], nextCursor=null, loading=false, loadVersion=0, generating=false;
 const grid=$('#newsgrid'), morewrap=$('#morewrap');
 function visible(){const rx=chips.find(([t])=>t===filter)?.[1];return rx?items.filter(n=>rx.test(n.title+' '+(n.summary||''))):items}
 function render(){
  const list=visible();
  if(list.length){
   grid.innerHTML=list.map(n=>{
    const isOfficial=n.is_official_alfa||(n.sources_grounding&&JSON.stringify(n.sources_grounding).toLowerCase().includes('альфа'));
    const badge=isOfficial?`<span class="alfa-badge" title="Сформировано на основе официальной статистики и аналитики Альфа-Банка"><span class="alfa-mini-logo">А</span> Статистика Альфа-Банка</span>`:'';
    return `<article class="article"><div class="article-meta"><span class="tag">Инсайт</span>${badge}</div><h2>${esc(n.title)}</h2><p>${esc(n.summary||'')}</p><button class="ask" data-ask="${esc(n.id)}">✦ &nbsp; Подробнее &nbsp; ↗</button></article>`;
   }).join('');
  }else if(items.length){
   grid.innerHTML=`<p class="empty" style="grid-column:1/-1">По этой рубрике пока нет инсайтов. Выберите «Все новости» или измените запрос.</p>`;
  }else{
   grid.innerHTML=`
    <div class="empty-feed-card" style="grid-column:1/-1;background:var(--surface,#fff);border-radius:16px;padding:36px 20px;text-align:center;box-shadow:0 2px 14px rgba(0,0,0,.05);border:1px solid rgba(0,0,0,.06)">
      <div style="font-size:32px;margin-bottom:10px;color:#ef3124">✦</div>
      <h3 style="font-size:20px;font-weight:700;margin-bottom:8px">Сформируйте персональную ленту инсайтов</h3>
      <p style="color:#666;max-width:540px;margin:0 auto 20px auto;line-height:1.5;font-size:14px">
        Для компании «${esc(CompanyContext.current?.name || '')}» ещё не сформирована персональная лента. Запустите генерацию, чтобы AI-агент подобрал релевантные события, риски и официальную аналитику Альфа-Банка.
      </p>
      <button class="btn red" id="ctaGenerateFeed" type="button" style="color:#fff;padding:12px 26px;border-radius:10px;font-weight:600;font-size:14px">
        ✦ Сгенерировать персональную ленту
      </button>
    </div>
   `;
   const cta=$('#ctaGenerateFeed');if(cta)cta.onclick=triggerGeneration;
  }
  morewrap.innerHTML=nextCursor?'<button class="btn gray" id="loadMore">Показать ещё</button>':'';
  const lm=$('#loadMore');if(lm)lm.onclick=()=>load(false);
 }
 async function triggerGeneration(){
  if(generating)return;
  const companyId=CompanyContext.current?.id;
  if(!companyId)return;
  generating=true;
  const topBtn=$('#generateFeedBtn');
  if(topBtn){topBtn.disabled=true;topBtn.innerHTML='<span class="alfa-spin-inline">◌</span><span>Генерируем инсайты…</span>';}
  const banner=$('#companyAddedBanner');if(banner)banner.remove();
  grid.innerHTML=`
    <div class="generating-feed-card" style="grid-column:1/-1;background:var(--surface,#fff);border-radius:16px;padding:48px 20px;text-align:center;box-shadow:0 2px 14px rgba(0,0,0,.05);border:1px solid rgba(0,0,0,.06)">
      <div class="alfa-spinner"></div>
      <h3 style="font-size:19px;font-weight:700;margin:16px 0 8px 0">AI-агент формирует персональную ленту инсайтов…</h3>
      <p style="color:#666;max-width:520px;margin:0 auto 12px auto;line-height:1.5;font-size:14px">
        Анализируем отраслевой профиль «${esc(CompanyContext.current?.name || '')}», сопоставляем с макростатистикой и официальной аналитикой Альфа-Банка.
      </p>
      <small style="color:#999">Обычно это занимает от 15 до 40 секунд</small>
    </div>
  `;
  morewrap.innerHTML='';
  try{
   const res=await Backend.generateFeed(companyId);
   items=res.items||[];
   nextCursor=res.next_cursor||null;
   render();
  }catch(err){
   grid.innerHTML=`
     <div style="grid-column:1/-1;background:var(--surface,#fff);border-radius:16px;padding:32px 20px;text-align:center;border:1px solid #ffd5ce">
       <p style="color:#cf2c21;font-weight:600;margin-bottom:12px">Не удалось сгенерировать ленту: ${esc(err.message||'Ошибка сервиса')}</p>
       <button class="btn red" id="retryGenerateBtn" type="button" style="color:#fff">Попробовать снова</button>
     </div>
   `;
   const rb=$('#retryGenerateBtn');if(rb)rb.onclick=triggerGeneration;
  }finally{
   generating=false;
   if(topBtn){topBtn.disabled=false;topBtn.innerHTML='<span style="color:#ef3124;font-size:15px">✦</span><span>Сгенерировать инсайты</span>';}
  }
 }
 const gf=$('#generateFeedBtn');if(gf)gf.onclick=triggerGeneration;
 const bg=$('#bannerGenerateBtn');if(bg)bg.onclick=triggerGeneration;
  async function load(reset=true){
   if(loading&&!reset)return;
   const version=reset?++loadVersion:loadVersion;loading=true;
   const companyId=CompanyContext.current?.id;
   if(reset&&!items.length){grid.innerHTML='<p class="empty" style="grid-column:1/-1">Загружаем персональную ленту инсайтов…</p>';morewrap.innerHTML='';}
   try{
    if(!companyId)throw new Error('Компания не выбрана. Вернитесь в «Мои компании».');
    if(reset){
     const cached=await Backend.insights(companyId,{q:query||undefined,limit:20,cached:true});
     if(version!==loadVersion)return;
     if(cached.items?.length){items=cached.items;nextCursor=cached.next_cursor||null;render();}
    }
    const result=await Backend.insights(companyId,{q:query||undefined,cursor:reset?undefined:nextCursor||undefined,limit:20});
    if(version!==loadVersion)return;
    items=reset?(result.items||[]):items.concat(result.items||[]);
    nextCursor=result.next_cursor||null;
    if(items.length && chats.length){
     let healed=false;
     chats.forEach(c=>{
      if(c.companyId!==companyId)return;
      const exists=items.some(it=>it.id===c.insightId);
      if(!exists){
       const cTitle=(c.title||'').toLowerCase().trim();
       const m=items.find(it=>{
        const itTitle=(it.title||'').toLowerCase().trim();
        return cTitle && (itTitle.includes(cTitle)||cTitle.includes(itTitle));
       });
       if(m){c.insightId=m.id;c.title=m.title;healed=true;}
      }
     });
     if(healed){save();const b=$('#chatsButton span');if(b)b.textContent=serverChats().length;}
    }
    render();
   }catch(error){if(version===loadVersion&&!items.length)grid.innerHTML=`<p class="empty" style="grid-column:1/-1">${esc(error.message)}</p>`;}
  finally{if(version===loadVersion)loading=false;}
 }
 document.querySelectorAll('[data-filter]').forEach(b=>b.onclick=()=>{filter=b.dataset.filter;document.querySelectorAll('[data-filter]').forEach(x=>x.classList.toggle('selected',x===b));render()});
 let timer;$('.search').addEventListener('input',e=>{clearTimeout(timer);timer=setTimeout(()=>{query=e.target.value.trim();load(true)},400)});
 load(true);
 Backend.companyProfile(CompanyContext.current?.id).then(p=>{
  if(!p)return;const parts=[];if(p.main_okved_name)parts.push(p.main_okved_name);if(p.city)parts.push(p.city);
  if(p.revenue_company)parts.push('выручка ≈ '+formatRevenue(p.revenue_company)+' ₽');
  const line=$('#companyProfileLine');if(line&&parts.length)line.textContent='Компания: '+parts.join(' · ');
 }).catch(()=>{});
}
if(page==='chat'){
 const params=new URLSearchParams(location.search);
 const insightId=params.get('insightId')||params.get('insight_id');
 let insight=null, thread=null, messages=[], busy=false, limitReached=false;
 if(!insightId){
  $('#app').innerHTML=`<div class="pagehead"><h1>Чат не найден</h1><a class="btn" href="news.html">← К новостям</a></div><p>Откройте инсайт в ленте и нажмите «Подробнее», чтобы начать обсуждение.</p>`;
 }else{
   $('#app').innerHTML=`<div class="chatlayout"><div class="pagehead"><div><div class="eyebrow">AI-ассистент · Event-Intel</div><h1 class="chat-title" id="chatTitle">Загружаем инсайт…</h1></div></div><div class="headbuttons" style="margin-bottom:22px"><a class="btn" href="news.html">← К новостям</a>${chatButton()}</div><section class="chatbox"><div class="context"><small>КОНТЕКСТ ИНСАЙТА</small><span id="insightContext">Загружаем…</span></div><div class="messages" id="messages" aria-live="polite"></div><p class="chat-error" id="chatNotice" hidden role="alert"></p><div class="suggestions">${['Кратко о главном','Что это значит для нашего бизнеса?','С чего начать?'].map(t=>`<button data-prompt="${t}">${t}</button>`).join('')}</div><form class="composer"><textarea rows="1" placeholder="Задайте вопрос по инсайту…" aria-label="Сообщение" maxlength="4000" required></textarea><button type="submit" aria-label="Отправить сообщение">↑</button></form></section><p class="note">Диалог идёт через бэкенд: POST /api/v1/chats/{id}/messages. Ответы генерирует AI-агент с учётом профиля компании; максимум 20 сообщений в чате.</p>${footer}</div>`;
  const $msgs=$('#messages'), notice=$('#chatNotice'), composer=$('.composer'), input=$('.composer textarea'), sendBtn=$('.composer button');
  const greeting='Здесь можно обсудить инсайт с AI-ассистентом Event-Intel. Задайте вопрос — ассистент учтёт профиль вашей компании, риски и позицию Альфа-Банка.';
  function renderMessages(){
   const htmls=[];
   if(insight){
    htmls.push(`<div class="message ai detailed-card"><div class="ai-label">✦ АЛЬФА АССИСТЕНТ · ДЕТАЛИЗАЦИЯ ИНСАЙТА</div><div class="message-body">${renderMarkdown(formatDetailedInsightMarkdown(insight))}</div></div>`);
   }else{
    htmls.push(`<div class="message ai"><div class="ai-label">✦ АЛЬФА АССИСТЕНТ · EVENT-INTEL</div><div class="message-body">${renderMarkdown(greeting)}</div></div>`);
   }
   messages.forEach(m=>{
    if(m.role==='user'){
     htmls.push(`<div class="message user"><div class="message-body">${renderMarkdown(m.content)}</div></div>`);
    }else{
     htmls.push(`<div class="message ai"><div class="ai-label">✦ АЛЬФА АССИСТЕНТ · EVENT-INTEL</div><div class="message-body">${renderMarkdown(m.content)}</div></div>`);
    }
   });
   $msgs.innerHTML=htmls.join('');
   $msgs.lastElementChild?.scrollIntoView({behavior:'smooth',block:'nearest'});
  }
  function showTyping(){$msgs.insertAdjacentHTML('beforeend','<div class="message ai" id="typing"><div class="ai-label">✦ АЛЬФА АССИСТЕНТ · EVENT-INTEL</div><div class="message-body">Ассистент анализирует инсайт и готовит ответ…</div></div>');$('#typing').scrollIntoView({behavior:'smooth',block:'nearest'})}
  function hideTyping(){$('#typing')?.remove()}
  function touchChat(){
   if(!thread || !messages || messages.length === 0) return;
   const currentCompanyId = CompanyContext.current?.id || '';
   const title = insight?.title || 'Инсайт';
   const normTitle = title.toLowerCase().trim();
   const rec = {
    insightId,
    threadId: thread.id,
    companyId: currentCompanyId,
    title,
    updated: Date.now(),
    hasMessages: true
   };
   const idx = chats.findIndex(c =>
    c.companyId === currentCompanyId &&
    (c.insightId === insightId || c.threadId === thread.id || ((c.title || '').toLowerCase().trim() === normTitle))
   );
   if(idx >= 0){
    chats[idx] = rec;
   }else{
    chats.unshift(rec);
   }
   save();
   const countEl = document.querySelector('#chatsButton span');
   if(countEl) countEl.textContent = serverChats().length;
  }
  async function boot(){
   try{
    insight=await Backend.insight(insightId);
   }catch(error){
    const currentCompanyId=CompanyContext.current?.id;
    let healedInsight=null;
    if(currentCompanyId){
     try{
      const feed=await Backend.insights(currentCompanyId,{limit:50});
      const oldChat=chats.find(c=>c.insightId===insightId);
      const targetTitle=(oldChat?.title||'').toLowerCase().trim();
      const matched=(feed.items||[]).find(it=>{
       const itTitle=(it.title||'').toLowerCase().trim();
       return targetTitle && (itTitle.includes(targetTitle)||targetTitle.includes(itTitle));
      });
      if(matched){
       healedInsight=await Backend.insight(matched.id);
       if(oldChat){oldChat.insightId=matched.id;oldChat.title=matched.title;save();}
       try{history.replaceState(null,'',`chat.html?insightId=${encodeURIComponent(matched.id)}&companyId=${encodeURIComponent(currentCompanyId)}`);}catch{}
      }
     }catch{}
    }
    if(healedInsight){
     insight=healedInsight;
    }else{
     const deadIdx=chats.findIndex(c=>c.insightId===insightId);
     if(deadIdx>=0){
      chats.splice(deadIdx,1);save();
      const countEl=document.querySelector('#chatsButton span');if(countEl)countEl.textContent=serverChats().length;
     }
     $('#chatTitle').textContent='Инсайт обновлён или недоступен';
     $('#insightContext').textContent='';
     notice.hidden=false;
     notice.innerHTML='Этот инсайт был обновлен или больше не доступен.<br><br><a class="btn red" href="news.html" style="display:inline-flex;color:#fff;margin-top:8px">← Перейти в ленту новостей</a>';
     return;
    }
   }
   if(insight.company_id!==CompanyContext.current?.id){$('#chatTitle').textContent='Инсайт другой компании';$('#insightContext').textContent='';notice.hidden=false;notice.textContent='Откройте этот инсайт из ленты соответствующей компании.';return;}
   $('#chatTitle').textContent=insight.title;$('#chatTitle').title=insight.title;
   document.title=(insight.title||'AI-ассистент')+' — Альфа-Бизнес';
   const isOfficial=insight.is_official_alfa||(insight.sources_grounding&&JSON.stringify(insight.sources_grounding).toLowerCase().includes('альфа'));
   $('#insightContext').innerHTML=(isOfficial?'<div style="margin-bottom:8px"><span class="alfa-badge"><span class="alfa-mini-logo">А</span> Официальная статистика Альфа-Банка</span></div>':'')+esc(insight.summary||insight.event_facts||'');
   renderMessages();
   try{thread=await Backend.chatThread(insight.id);}
   catch(error){notice.hidden=false;notice.textContent='Не удалось открыть чат: '+(error.message||'попробуйте позже.');return;}
   try{const page=await Backend.chatMessages(thread.id,{limit:50});messages=(page.items||[]).map(m=>({id:m.id,role:m.role,content:m.content}));}
   catch{messages=[];}
   renderMessages();
   if(messages.length > 0){
    touchChat();
   }
  }
  async function send(t){
   t=String(t||'').trim();
    if(!t||busy||limitReached||!thread)return false;
   const optimistic=messages.push({role:'user',content:t})-1;
   renderMessages();showTyping();busy=true;sendBtn.disabled=true;notice.hidden=true;
   try{
    const exchange=await Backend.sendChatMessage(thread.id,t);
    messages[optimistic]=exchange.user?.content?{id:exchange.user.id,role:'user',content:exchange.user.content}:{role:'user',content:t};
     messages.push({id:exchange.assistant?.id,role:'assistant',content:(exchange.assistant?.content||'').trim()});
     touchChat();
     return true;
   }catch(error){
    messages.splice(optimistic,1);
     notice.hidden=false;notice.textContent=error.message||'Не удалось отправить сообщение.';
     if(error.code==='limit_reached'){limitReached=true;sendBtn.disabled=true;input.placeholder='Лимит сообщений в этом чате достигнут';}
     return false;
   }finally{
    hideTyping();busy=false;if(!limitReached)sendBtn.disabled=false;renderMessages();
   }
  }
   async function submitInput(){const value=input.value;if(await send(value)&&input.value===value)input.value=''}
   composer.onsubmit=e=>{e.preventDefault();submitInput()};
   input.onkeydown=e=>{if(e.key==='Enter'&&!e.shiftKey){e.preventDefault();submitInput()}};
  document.querySelectorAll('[data-prompt]').forEach(b=>b.onclick=()=>send(b.dataset.prompt));
  boot();
 }
}
document.addEventListener('click',e=>{
 const b=e.target.closest('[data-ask]');
 if(b){const cid=CompanyContext.current?.id||'';location.href='chat.html?insightId='+encodeURIComponent(b.dataset.ask)+(cid?'&companyId='+encodeURIComponent(cid):'')}
 const d=e.target.closest('[data-demo]');
 if(d){e.preventDefault();alert('Раздел «'+d.dataset.demo+'» показан для соответствия макету. Подключены лента инсайтов и чаты.')}
 if(e.target.closest('#chatsButton')){
  if($('#chatdrawer')){$('#chatdrawer').remove();return}
  const panel=document.createElement('section');panel.id='chatdrawer';panel.className='drawer';panel.setAttribute('aria-label','Последние чаты');
  panel.innerHTML=`<h3>Последние чаты <button style="float:right;background:none" aria-label="Закрыть" id="closechats">×</button></h3>${serverChats().length?serverChats().slice().sort((a,b)=>b.updated-a.updated).map(c=>`<a class="chatlink" href="chat.html?insightId=${encodeURIComponent(c.insightId)}&companyId=${encodeURIComponent(c.companyId||CompanyContext.current?.id||'')}"><strong>${esc(c.title)}</strong><small>${new Date(c.updated).toLocaleString('ru-RU',{day:'numeric',month:'long',hour:'2-digit',minute:'2-digit'})}</small></a>`).join(''):'<div class="empty">Здесь появятся ваши чаты.<br>Нажмите «Подробнее» под любым инсайтом.</div>'}`;
  document.body.append(panel);CompanyContext.preserveNavigation();$('#closechats').onclick=()=>panel.remove();
 }else if($('#chatdrawer')&&!e.target.closest('#chatdrawer'))$('#chatdrawer').remove();
});
document.addEventListener('keydown',e=>{if(e.key==='Escape')$('#chatdrawer')?.remove()});

CompanyContext.preserveNavigation();
const toggle = $('#companyToggle'), menu = $('#companyMenu'), options = $('#companyOptions');
if (toggle && menu && options) {
 let loading = false, choosing = false;
 function closeMenu() { menu.hidden = true; toggle.setAttribute('aria-expanded','false'); }
 async function openMenu() {
  menu.hidden = false; toggle.setAttribute('aria-expanded','true');
  if (loading) return;
  loading = true; options.textContent = 'Загружаем компании…';
  try {
   const companies = await CompanyContext.api.listForCurrentUser();
   options.replaceChildren();
   if (!companies.length) options.textContent = 'У вас пока нет компаний.';
   companies.forEach(company => {
    const button = document.createElement('button');
    button.type = 'button';
    const isCurrent = company.id === CompanyContext.current?.id;
    button.className = 'company-option' + (isCurrent ? ' selected-current' : '');
    button.innerHTML = `<span style="display:inline-flex;align-items:center;gap:6px"><span>${esc(company.name)}</span>${company.demo ? '<small style="opacity:.6">· демо</small>' : ''}</span>${isCurrent ? '<span style="color:#ef3124;font-weight:700">✓</span>' : ''}`;
    button.style.display = 'flex';
    button.style.justifyContent = 'space-between';
    button.style.alignItems = 'center';
    button.onclick = async () => {
     if (isCurrent) { closeMenu(); return; }
     if (choosing) return;
     choosing = true;
     options.querySelectorAll('button').forEach(item => item.disabled = true);
     button.textContent = 'Открываем компанию…';
     try { await CompanyContext.select(company.id); }
     catch (error) {
      choosing = false; await openMenu();
      const err = document.createElement('p'); err.className = 'company-error';
      err.textContent = error.message || 'Не удалось открыть компанию. Попробуйте ещё раз.';
      options.append(err);
     }
    };
    options.append(button);
   });
  } catch { options.textContent = 'Не удалось загрузить компании. Закройте список и попробуйте ещё раз.'; }
  finally { loading = false; }
 }
 if (new URLSearchParams(location.search).get('companyAdded') === '1') {
  const notice=document.createElement('p');notice.className='company-success';notice.setAttribute('role','status');notice.textContent='Компания добавлена. Выберите её в списке «Мои компании».';$('#app').prepend(notice);openMenu();
 }
 toggle.onclick = () => menu.hidden ? openMenu() : closeMenu();
 toggle.onkeydown = async event => { if(event.key === 'ArrowDown') { event.preventDefault(); await openMenu(); options.querySelector('button')?.focus(); } };
 document.addEventListener('click', event => { if (!event.target.closest('.company-picker')) closeMenu(); });
 document.addEventListener('keydown', event => { if (event.key === 'Escape' && !menu.hidden) { closeMenu(); toggle.focus(); } });
}
})();
