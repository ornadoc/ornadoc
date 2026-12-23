document.querySelectorAll(".orna-nav").forEach(function(nav){var here=location.href.split("#")[0].replace(/\/index\.html$/,"/"),best=null,len=0;
nav.querySelectorAll("a[href]").forEach(function(a){var u=a.href.split("#")[0].replace(/\/index\.html$/,"/");
if(u===here){best=a;len=1e9}else if(/\/$/.test(u)&&here.indexOf(u)===0&&u.length>len&&a!==nav.querySelector("a")){best=a;len=u.length}});
if(best){best.setAttribute("aria-current",len===1e9?"page":"true");
var u=best.closest("ul");if(u)u.scrollLeft+=best.getBoundingClientRect().left-u.getBoundingClientRect().left-u.clientWidth/3}})