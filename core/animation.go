package core

import "strings"

// animationCSS holds the keyframes of the animate: property (props/animation.go).
// Every entrance effect also runs --orna-t from 0 to 1, which charts use to reveal their
// data point by point. Print (PDF) and reduced motion show the final state; a
// hidden slide holds its animations so they replay when it is shown. The attention
// effects (pulse to spin) move a block already there, so they leave --orna-t alone.
// Effects such as drop and roll outgrow a phone screen while they play: clipping at
// the window edge keeps the page from scrolling sideways, and sticky blocks still stick.
// Wipes end at a negative inset so shadows outside the block stay visible.
const animationCSS = `@property --orna-t{syntax:"<number>";inherits:true;initial-value:1}
@keyframes orna-draw{from{--orna-t:0}to{--orna-t:1}}
@keyframes orna-fade{from{opacity:0;--orna-t:0}to{--orna-t:1}}
@keyframes orna-zoom{from{opacity:0;transform:scale(.85);--orna-t:0}to{--orna-t:1}}
@keyframes orna-slide-up{from{opacity:0;transform:translateY(1.5em);--orna-t:0}to{--orna-t:1}}
@keyframes orna-slide-down{from{opacity:0;transform:translateY(-1.5em);--orna-t:0}to{--orna-t:1}}
@keyframes orna-slide-left{from{opacity:0;transform:translateX(2em);--orna-t:0}to{--orna-t:1}}
@keyframes orna-slide-right{from{opacity:0;transform:translateX(-2em);--orna-t:0}to{--orna-t:1}}
@keyframes orna-pop{0%{opacity:0;transform:scale(.5);--orna-t:0}70%{opacity:1;transform:scale(1.08)}100%{--orna-t:1}}
@keyframes orna-flip{from{opacity:0;transform:perspective(600px) rotateX(-80deg);--orna-t:0}to{--orna-t:1}}
@keyframes orna-rotate{from{opacity:0;transform:rotate(-15deg) scale(.85);--orna-t:0}to{--orna-t:1}}
@keyframes orna-blur{from{opacity:0;filter:blur(12px);--orna-t:0}to{--orna-t:1}}
@keyframes orna-bounce{0%{opacity:0;transform:translateY(-2em);--orna-t:0}45%{opacity:1;transform:none}65%{transform:translateY(-.6em)}80%{transform:none}90%{transform:translateY(-.2em)}100%{transform:none;--orna-t:1}}
@keyframes orna-pulse{0%,100%{transform:none}50%{transform:scale(1.06)}}
@keyframes orna-shake{0%,100%{transform:none}20%,60%{transform:translateX(-.4em)}40%,80%{transform:translateX(.4em)}}
@keyframes orna-wipe-right{from{clip-path:inset(-2em 100% -2em -2em);--orna-t:0}to{clip-path:inset(-2em -2em -2em -2em);--orna-t:1}}
@keyframes orna-wipe-left{from{clip-path:inset(-2em -2em -2em 100%);--orna-t:0}to{clip-path:inset(-2em -2em -2em -2em);--orna-t:1}}
@keyframes orna-wipe-up{from{clip-path:inset(100% -2em -2em -2em);--orna-t:0}to{clip-path:inset(-2em -2em -2em -2em);--orna-t:1}}
@keyframes orna-wipe-down{from{clip-path:inset(-2em -2em 100% -2em);--orna-t:0}to{clip-path:inset(-2em -2em -2em -2em);--orna-t:1}}
@keyframes orna-unfold{from{opacity:0;transform:scaleY(0);transform-origin:top;--orna-t:0}to{transform-origin:top;--orna-t:1}}
@keyframes orna-expand{from{opacity:0;transform:scaleX(0);--orna-t:0}to{--orna-t:1}}
@keyframes orna-drop{from{opacity:0;transform:scale(1.6);--orna-t:0}to{--orna-t:1}}
@keyframes orna-roll{from{opacity:0;transform:translateX(-3em) rotate(-120deg);--orna-t:0}to{--orna-t:1}}
@keyframes orna-skew{0%{opacity:0;transform:translateX(3em) skewX(-25deg);--orna-t:0}70%{opacity:1;transform:skewX(8deg)}100%{transform:none;--orna-t:1}}
@keyframes orna-swing{0%{opacity:0;transform:rotate(-30deg);transform-origin:top;--orna-t:0}40%{opacity:1;transform:rotate(15deg)}60%{transform:rotate(-8deg)}80%{transform:rotate(4deg)}100%{transform:none;transform-origin:top;--orna-t:1}}
@keyframes orna-wobble{0%,100%{transform:none}15%{transform:translateX(-.6em) rotate(-5deg)}30%{transform:translateX(.4em) rotate(3deg)}45%{transform:translateX(-.3em) rotate(-3deg)}60%{transform:translateX(.2em) rotate(2deg)}75%{transform:translateX(-.1em) rotate(-1deg)}}
@keyframes orna-tada{0%,100%{transform:none}10%,20%{transform:scale(.92) rotate(-3deg)}30%,50%,70%,90%{transform:scale(1.08) rotate(3deg)}40%,60%,80%{transform:scale(1.08) rotate(-3deg)}}
@keyframes orna-jello{0%,100%{transform:none}22%{transform:skew(-12deg,-12deg)}33%{transform:skew(6deg,6deg)}44%{transform:skew(-3deg,-3deg)}55%{transform:skew(1.5deg,1.5deg)}66%{transform:skew(-.7deg,-.7deg)}}
@keyframes orna-heartbeat{0%,28%,70%,100%{transform:none}14%,42%{transform:scale(1.12)}}
@keyframes orna-float{0%,100%{transform:none}50%{transform:translateY(-.5em)}}
@keyframes orna-flash{0%,50%,100%{opacity:1}25%,75%{opacity:.2}}
@keyframes orna-spin{from{transform:none}to{transform:rotate(360deg)}}
@media screen{html,body{overflow-x:clip}.orna-slide:not(.orna-on) *{animation:none!important}}
@media print,(prefers-reduced-motion:reduce){*{animation:none!important}}
`

// usesAnimation reports whether a rendered body has an animate: style.
func usesAnimation(body string) bool { return strings.Contains(body, "animation:orna-") }
