(() => {
 const page=document.body.dataset.page;
 const form=document.querySelector('form'), status=document.querySelector('#formStatus'), submit=form.querySelector('[type="submit"]');
 if(page==='login' && Backend.session()){location.replace('index.html');return;}
 if(page==='add-company' && !Backend.session()){location.replace('login.html');return;}
 const toggle=document.querySelector('#showPassword');
 if(toggle)toggle.onclick=()=>{const input=document.querySelector('#password');const visible=input.type==='password';input.type=visible?'text':'password';toggle.textContent=visible?'Скрыть':'Показать';toggle.setAttribute('aria-pressed',String(visible));};
 const demoFill=document.querySelector('#demoFill');
 if(demoFill)demoFill.onclick=()=>{document.querySelector('#login').value='user1@test.com';document.querySelector('#password').value='pass1';status.textContent='';};
 let busy=false;
 form.addEventListener('submit',async event=>{
  event.preventDefault();if(busy||!form.reportValidity())return;
  status.textContent='';status.className='form-status';
  const values=new FormData(form);
  const original=submit.textContent;busy=true;submit.disabled=true;submit.textContent=page==='login'?'Входим…':'Добавляем…';form.setAttribute('aria-busy','true');
  try {
   if(page==='login'){
    // Реальный вход: POST {AUTH}/login с {email, password} через Backend.login.
    await Backend.login({login:values.get('login'),password:values.get('password')});
    document.querySelector('#password').value='';
    location.assign('index.html');
   }else{
    const created=await Backend.createCompany(Backend.session()?.accessToken,{type:values.get('type'),name:values.get('name'),industries:String(values.get('industries')).split(/[,;\n]/).map(v=>v.trim()).filter(Boolean),country:values.get('country'),city:values.get('city')});
    try{sessionStorage.setItem('alfa-selected-company',JSON.stringify({id:created.id,name:created.name}));}catch{}
    location.assign('news.html?companyId='+encodeURIComponent(created.id)+'&companyAdded=1');
   }
  }catch(error){status.textContent=error.message||'Не удалось отправить форму. Попробуйте ещё раз.';busy=false;submit.disabled=false;submit.textContent=original;form.removeAttribute('aria-busy');}
 });
})();
