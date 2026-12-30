document.querySelectorAll(".orna-search").forEach(function(box){var input=box.querySelector("input"),list=box.querySelector("ul");
var meta=document.querySelector('meta[name="orna-root"]'),root=meta?meta.content:"",loading=false,hashed=/\?v=/.test(document.currentScript.src);
function load(cb){if(window.ORNA_SEARCH)return cb();if(loading)return;loading=true;var s=document.createElement("script");
s.src=root+"_orna/search-index.js"+(hashed?"?v="+Math.floor(Date.now()/6e4):"");s.onload=function(){window.ORNA_SEARCH=window.ORNA_SEARCH||[];run()};s.onerror=function(){loading=false;list.innerHTML="<li><small>Search works in sites built with orna build &lt;folder&gt;.</small></li>"};document.head.appendChild(s)}
function snippet(t,q){var i=t.toLowerCase().indexOf(q);if(i<0)return t.slice(0,110);return(i>40?"...":"")+t.slice(Math.max(0,i-40),i+80)+"..."}
function run(){var q=input.value.trim().toLowerCase();list.innerHTML="";if(q.length<2)return;load(function(){
var terms=q.split(/\s+/),hits=(window.ORNA_SEARCH||[]).filter(function(p){var h=(p.title+" "+p.text).toLowerCase();return terms.every(function(t){return h.indexOf(t)>=0})}).slice(0,8);
if(!hits.length){list.innerHTML="<li><small>No results</small></li>";return}
hits.forEach(function(p){var li=document.createElement("li"),a=document.createElement("a"),b=document.createElement("b"),s=document.createElement("small");
a.href=root+p.url;b.textContent=p.title;s.textContent=snippet(p.text,terms[0]);a.appendChild(b);a.appendChild(s);li.appendChild(a);list.appendChild(li)})})}
input.addEventListener("input",run);input.addEventListener("focus",function(){if(!list.children.length)run()});
document.addEventListener("click",function(e){if(!box.contains(e.target))list.innerHTML=""});input.addEventListener("keydown",function(e){if(e.key==="Escape"){input.value="";list.innerHTML=""}})});