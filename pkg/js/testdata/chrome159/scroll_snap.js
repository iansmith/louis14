// Snapping on script scrolls and after layout, in the element scroller c.
// Each case logs its name and c's scroll offsets, or another element's, at
// each at().
const offsets = [];
const style = document.createElement("style"), host = document.createElement("div");
document.body.append(style, host);
const base = "body{margin:0} #c{width:100px;height:100px;overflow:hidden;position:relative}";
function at(n = document.getElementById("c")) {
	offsets.push(n.scrollLeft + "," + n.scrollTop);
}
function test(name, css, html, run) {
	style.textContent = base + css;
	host.innerHTML = html;
	const ids = {};
	for (const e of host.querySelectorAll("[id]")) ids[e.id] = e;
	offsets.length = 0;
	try { run(ids); } catch (e) { offsets.push(String(e)); }
	log(name + ": " + offsets.join(" "));
}

// Content larger than the scroller with room around an area i.
const room = " #w{width:600px;height:600px;display:flow-root}";
const oneArea = "<div id=c><div id=w><div id=i></div></div></div>";
// Areas placed by their left and top.
const scattered = " #w{position:relative;width:1000px;height:1000px} #w>*{position:absolute;width:50px;height:50px;scroll-snap-align:start}";
const fourAreas = "<div id=c><div id=w><div style='left:0;top:0'></div><div style='left:300px;top:20px'></div>" +
	"<div style='left:20px;top:300px'></div><div style='left:400px;top:400px'></div></div></div>";

test("horizontal mandatory",
	"#c{scroll-snap-type:x mandatory;display:flex} #c>*{flex:none;width:100px;height:300px;scroll-snap-align:start}",
	"<div id=c><div></div><div></div><div></div></div>",
	({ c }) => {
		c.scrollLeft=51; at();
		c.scrollLeft=149; at();
		c.scrollTo(151,20); at();
		c.scrollBy(-10,0); at();
		c.scrollTo(0,0); at();
		c.scrollBy(10,0); at();
		c.scrollBy(60,0); at();
		c.scrollBy({top:7}); at();
	});

test("vertical mandatory",
	"#c{scroll-snap-type:y mandatory} #c>*{height:80px;scroll-snap-align:start}",
	"<div id=c><div></div><div></div><div></div><div></div></div>",
	({ c }) => {
		c.scrollTop=30; at();
		c.scrollTop=50; at();
		c.scrollTop=130; at();
		c.scrollTop=1000; at();
		c.scrollBy(0,-1); at();
	});

test("proximity",
	"#c{scroll-snap-type:x proximity;display:flex} #c>*{flex:none;width:200px;height:50px;scroll-snap-align:start}",
	"<div id=c><div></div><div></div><div></div></div>",
	({ c }) => {
		for (const x of [10,33,34,60,100,150,166,167,190,233,234,300,350]) { c.scrollLeft=x; at(); }
	});

test("axis alone is proximity",
	"#c{scroll-snap-type:x;display:flex} #c>*{flex:none;width:300px;height:50px} #c>.s{scroll-snap-align:start}",
	"<div id=c><div></div><div class=s></div><div></div></div>",
	({ c }) => {
		for (const x of [200,266,267,310,340]) { c.scrollLeft=x; at(); }
	});

test("start center and end",
	"#c{scroll-snap-type:x mandatory;display:flex} #c>*{flex:none;width:60px;height:50px;margin:0 70px}",
	"<div id=c><div style='scroll-snap-align:start'></div><div style='scroll-snap-align:center'></div><div style='scroll-snap-align:end'></div></div>",
	({ c }) => {
		for (const x of [0,100,130,180,220,250,280,400]) { c.scrollLeft=x; at(); }
	});

test("block then inline alignment",
	"#c{scroll-snap-type:both mandatory} #i{width:60px;height:60px;margin:200px;scroll-snap-align:start end}" + room,
	oneArea,
	({ c, i }) => {
		c.scrollTo(150,190); at();
		i.style.scrollSnapAlign='end start'; at();
		i.style.scrollSnapAlign='none center'; at();
		c.scrollTo(100,37); at();
	});

test("container axis decides",
	"#c{scroll-snap-type:x mandatory} #i{width:60px;height:60px;margin:200px;scroll-snap-align:start}" + room,
	oneArea,
	({ c }) => {
		c.scrollTo(150,190); at();
		c.style.scrollSnapType='y mandatory'; at();
		c.scrollTo(33,20); at();
		c.style.scrollSnapType='block mandatory'; c.scrollTo(33,20); at();
		c.style.scrollSnapType='inline mandatory'; at();
	});

test("right to left",
	"#c{scroll-snap-type:x mandatory;direction:rtl;display:flex} #c>*{flex:none;width:80px;height:50px;scroll-snap-align:start}",
	"<div id=c><div></div><div></div><div></div><div></div></div>",
	({ c }) => {
		c.scrollLeft=-30; at();
		c.scrollLeft=-50; at();
		c.scrollLeft=-130; at();
		c.scrollLeft=-1000; at();
		c.scrollBy(1,0); at();
		c.scrollBy(200,0); at();
	});

test("right to left end",
	"#c{scroll-snap-type:x mandatory;direction:rtl;display:flex} #c>*{flex:none;width:80px;height:50px;scroll-snap-align:end}",
	"<div id=c><div></div><div></div><div></div><div></div></div>",
	({ c }) => {
		c.scrollLeft=-30; at();
		c.scrollLeft=-90; at();
		c.scrollLeft=-130; at();
		c.scrollLeft=-1000; at();
	});

test("vertical-rl",
	"#c{writing-mode:vertical-rl;scroll-snap-type:both mandatory} #i{width:60px;height:60px;margin:200px;scroll-snap-align:start end}" + room,
	oneArea,
	({ c, i }) => {
		c.scrollTo(-250,190); at();
		i.style.scrollSnapAlign='end start'; at();
		c.style.scrollSnapType='block mandatory'; at();
		c.scrollTo(-100,11); at();
		c.style.scrollSnapType='inline mandatory'; c.scrollTo(-100,11); at();
	});

test("vertical-lr",
	"#c{writing-mode:vertical-lr;scroll-snap-type:block mandatory;} #c>*{width:80px;height:50px;scroll-snap-align:start}",
	"<div id=c><div></div><div></div><div></div></div>",
	({ c }) => {
		c.scrollLeft=30; at();
		c.scrollLeft=50; at();
		c.scrollLeft=130; at();
	});

test("sideways-lr",
	"#c{writing-mode:sideways-lr;scroll-snap-type:both mandatory} #i{width:60px;height:60px;margin:200px;scroll-snap-align:start}" + room,
	oneArea,
	({ c, i }) => {
		c.scrollTo(150,-200); at();
		i.style.scrollSnapAlign='end'; at();
	});

test("area of another writing mode",
	"#c{scroll-snap-type:both mandatory} #i{writing-mode:vertical-rl;width:60px;height:60px;margin:200px;scroll-snap-align:start end}" + room,
	oneArea,
	({ c, i }) => {
		c.scrollTo(150,190); at();
		i.style.scrollSnapAlign='end start'; at();
	});

test("large area uses its own direction",
	"#c{scroll-snap-type:x mandatory} #i{direction:rtl;width:150px;height:60px;margin:0 200px;scroll-snap-align:start} #w{width:600px;height:50px;display:flow-root}",
	oneArea,
	({ c, i }) => {
		c.scrollTo(0,0); at();
		c.scrollTo(400,0); at();
		c.scrollTo(225,0); at();
		i.style.width='90px'; at();
	});

test("scroll-padding",
	"#c{scroll-snap-type:both mandatory;scroll-padding:10px 20% 5px 15px} #i{width:40px;height:40px;margin:200px;scroll-snap-align:start}" + room,
	oneArea,
	({ c, i }) => {
		c.scrollTo(150,190); at();
		i.style.scrollSnapAlign='end'; at();
		i.style.scrollSnapAlign='center'; at();
		c.style.scrollPadding='auto'; at();
		c.style.scrollPaddingInlineStart='30px'; at();
		c.style.scrollPadding='70%'; at();
	});

test("scroll-margin",
	"#c{scroll-snap-type:both mandatory} #i{width:40px;height:40px;margin:200px;scroll-snap-align:start;scroll-margin:10px 20px 5px 15px}" + room,
	oneArea,
	({ c, i }) => {
		c.scrollTo(150,190); at();
		i.style.scrollSnapAlign='end'; at();
		i.style.scrollSnapAlign='center'; at();
		i.style.scrollSnapAlign='start'; i.style.scrollMargin='-8px'; at();
		i.style.scrollMarginBlockStart='1em'; at();
		i.style.fontSize='20px'; at();
	});

test("borders padding and scrollbars",
	"#c{overflow:scroll;border:solid;border-width:7px 3px 5px 11px;padding:13px;scroll-snap-type:both mandatory} #i{width:40px;height:40px;margin:200px;scroll-snap-align:start}" + room,
	oneArea,
	({ c, i }) => {
		c.scrollTo(150,190); at();
		i.style.scrollSnapAlign='end'; at();
		i.style.scrollSnapAlign='center'; at();
		c.style.scrollPadding='50% 0 0 50%'; i.style.scrollSnapAlign='start'; at();
	});

test("the area is its border box",
	"#c{scroll-snap-type:x mandatory} #i{width:40px;height:40px;border:5px solid;padding:6px;margin:0 200px;scroll-snap-align:start} #w{width:600px;height:50px;display:flow-root}",
	oneArea,
	({ c, i }) => {
		c.scrollTo(150,0); at();
		i.style.scrollSnapAlign='end'; at();
	});

test("covering area",
	"#c{scroll-snap-type:y mandatory} #c>*{scroll-snap-align:start} .a{height:100px}.b{height:350px}",
	"<div id=c><div class=a></div><div class=b></div><div class=a></div></div>",
	({ c }) => {
		for (const y of [0,40,60,120,200,340,349,351,390,400,420,1000]) { c.scrollTop=y; at(); }
	});

test("covering area with an area inside",
	"#c{scroll-snap-type:y mandatory} .b{height:600px;scroll-snap-align:start;display:flow-root} .n{margin-top:300px;height:20px;scroll-snap-align:start}",
	"<div id=c><div class=b><div class=n></div></div></div>",
	({ c }) => {
		for (const y of [0,100,190,205,250,295,310,330,400,500]) { c.scrollTop=y; at(); }
		c.scrollTop=0; c.scrollBy(0,150); at();
		c.scrollBy(0,150); at();
		c.scrollBy(0,150); at();
	});

test("snap stop",
	"#c{scroll-snap-type:x mandatory;display:flex} #c>*{flex:none;width:100px;height:50px;scroll-snap-align:start} #c>.s{scroll-snap-stop:always}",
	"<div id=c><div></div><div></div><div class=s></div><div></div><div></div></div>",
	({ c }) => {
		c.scrollBy(400,0); at();
		c.scrollBy(200,0); at();
		c.scrollBy(-400,0); at();
		c.scrollBy(-300,0); at();
		c.scrollTo(400,0); at();
		c.scrollLeft=0; at();
	});

test("snap stop proximity",
	"#c{scroll-snap-type:x proximity;display:flex} #c>*{flex:none;width:200px;height:50px;scroll-snap-align:start} #c>.s{scroll-snap-stop:always}",
	"<div id=c><div></div><div class=s></div><div></div></div>",
	({ c }) => {
		c.scrollBy(300,0); at();
		c.scrollBy(100,0); at();
		c.scrollTo(0,0); c.scrollBy(100,0); at();
		c.scrollBy(10,0); at();
	});

test("scrollBy goes on in its direction",
	"#c{scroll-snap-type:x mandatory;display:flex} #c>*{flex:none;width:100px;height:50px;scroll-snap-align:start}",
	"<div id=c><div></div><div></div><div></div><div></div></div>",
	({ c }) => {
		c.scrollBy(1,0); at();
		c.scrollBy(-1,0); at();
		c.scrollBy(140,0); at();
		c.scrollBy(0,0); at();
		c.scrollBy(120,0); at();
		c.scrollBy(1000,0); at();
		c.scrollBy(1,0); at();
		c.scrollBy(-1000,0); at();
		c.scrollBy(0.4,0); at();
	});

test("both axes need a common view",
	"#c{scroll-snap-type:both mandatory}" + scattered,
	fourAreas,
	({ c }) => {
		for (const p of [[0,0],[290,0],[0,290],[310,290],[200,200],[390,410],[20,20],[700,700]]) { c.scrollTo(...p); at(); }
	});

test("pair needs one area",
	"#c{scroll-snap-type:pair mandatory}" + scattered,
	fourAreas,
	({ c }) => {
		for (const p of [[0,0],[290,0],[0,290],[310,290],[200,200],[390,410],[20,20],[700,700]]) { c.scrollTo(...p); at(); }
		c.scrollTo(0,0); c.scrollBy(10,100); at();
		c.scrollTo(0,0); c.scrollBy(100,10); at();
	});

test("both proximity",
	"#c{scroll-snap-type:both}" + scattered,
	fourAreas,
	({ c }) => {
		for (const p of [[0,0],[290,0],[0,290],[310,290],[200,200],[390,410],[20,20],[700,700],[430,360]]) { c.scrollTo(...p); at(); }
	});

test("nested scrollers",
	"#c{scroll-snap-type:y mandatory} #n{overflow:hidden;height:90px;margin-top:55px;scroll-snap-align:start;scroll-snap-type:y mandatory} #n>*{height:70px;scroll-snap-align:start} #t{height:400px}",
	"<div id=c><div id=n><div></div><div></div><div></div></div><div id=t></div></div>",
	({ c, n }) => {
		c.scrollTop=200; at();
		n.scrollTop=60; at(n);
		n.scrollTop=20; at(n);
		at();
	});

test("a scroller without snapping takes its areas",
	"#c{scroll-snap-type:y mandatory} #n{overflow:hidden;height:90px} #n>*{height:70px;scroll-snap-align:start} #t{height:400px}",
	"<div id=c><div id=n><div></div><div></div><div></div></div><div id=t></div></div>",
	({ c, n }) => {
		c.scrollTop=57; at();
		n.style.overflow='clip'; at();
		n.style.overflow='visible'; at();
	});

test("a scroller across the snap axis takes them too",
	"#c{scroll-snap-type:y mandatory} #n{overflow:hidden} #n>*{height:70px;width:200px;scroll-snap-align:start} #t{height:400px}",
	"<div id=c><div id=n><div></div><div></div><div></div></div><div id=t></div></div>",
	({ c }) => {
		c.scrollTop=57; at();
	});

test("transformed areas",
	"#c{scroll-snap-type:both mandatory} #i{width:60px;height:60px;margin:200px;scroll-snap-align:start}" + room,
	oneArea,
	({ c, w, i }) => {
		i.style.transform='translate(30px,-20px)'; c.scrollTo(200,200); at();
		i.style.transform='rotate(45deg)'; at();
		i.style.transform='scale(2)'; at();
		i.style.transform=''; w.style.transform='translateX(17px)'; at();
	});

test("relatively positioned area",
	"#c{scroll-snap-type:both mandatory} #i{position:relative;left:13px;top:-9px;width:60px;height:60px;margin:200px;scroll-snap-align:start}" + room,
	oneArea,
	({ c, i }) => {
		c.scrollTo(150,190); at();
		i.style.left='0'; at();
	});

test("absolutely positioned areas",
	"#c{scroll-snap-type:y mandatory} #i{position:absolute;top:170px;width:60px;height:60px;scroll-snap-align:start} #w{height:600px}",
	"<div id=c><div id=w><div><div id=i></div></div></div></div>",
	({ c }) => {
		c.scrollTop=100; at();
		c.style.position='static'; c.scrollTop=100; at();
	});

test("display none",
	"#c{scroll-snap-type:y mandatory} #i{height:60px;margin:200px;scroll-snap-align:start}" + room,
	oneArea,
	({ c, i }) => {
		c.scrollTop=100; at();
		i.style.display='none'; at();
		i.style.display=''; c.scrollTop=20; at();
		i.style.display='contents'; c.scrollTop=20; at();
		i.style.display=''; at();
		i.style.visibility='hidden'; c.scrollTop=20; at();
	});

test("inline areas",
	"#c{scroll-snap-type:y mandatory;line-height:20px;font-size:10px} #j{display:inline-block;width:30px;height:20px;vertical-align:top;scroll-snap-align:start} p{margin:0;height:200px}",
	"<div id=c><p></p><div><span id=j></span></div><p></p><p></p></div>",
	({ c, j }) => {
		c.scrollTop=100; at();
		j.style.scrollSnapAlign='none'; c.scrollTop=100; at();
	});

test("follows its area",
	"#c{scroll-snap-type:x mandatory;display:flex} #c>*{flex:none;width:100px;height:50px;scroll-snap-align:start}",
	"<div id=c><div id=p></div><div id=q></div><div id=r></div></div>",
	({ c, p, q }) => {
		c.scrollTo(100,0); at();
		c.style.paddingLeft='30px'; at();
		c.style.paddingLeft='90px'; at();
		c.style.paddingLeft='170px'; at();
		c.style.paddingLeft='0'; at();
		p.remove(); at();
		q.remove(); at();
	});

test("changes of the snap data",
	"#c{display:flex} #c>*{flex:none;width:100px;height:50px;scroll-snap-align:start}",
	"<div id=c><div id=p></div><div id=q></div><div id=r></div></div>",
	({ c, p }) => {
		c.scrollLeft=33; at();
		c.style.color='red'; at();
		c.style.scrollSnapType='x mandatory'; at();
		c.style.scrollPaddingLeft='10px'; at();
		p.style.scrollMarginLeft='-20px'; at();
		p.style.display='none'; at();
		c.style.scrollSnapType='none'; c.scrollLeft=33; at();
	});

test("area added",
	"#c{scroll-snap-type:y mandatory} #w{height:900px;position:relative}",
	"<div id=c><div id=w></div></div>",
	({ c, w }) => {
		c.scrollTop=33; at();
		let d=document.createElement('div'); d.style.cssText='position:absolute;top:140px;height:20px;width:20px;scroll-snap-align:start'; w.appendChild(d); at();
		let e=d.cloneNode(); e.style.top='130px'; w.appendChild(e); at();
		d.style.top='300px'; at();
		d.remove(); at();
	});

test("content that shrinks",
	"#c{scroll-snap-type:y mandatory} #c>*{height:100px;scroll-snap-align:start}",
	"<div id=c><div></div><div></div><div id=l></div></div>",
	({ c, l }) => {
		c.scrollTop=200; at();
		l.style.height='50px'; at();
		l.style.height='100px'; at();
	});

test("focused area wins a tie",
	"#c{scroll-snap-type:both mandatory}" + scattered,
	"<div id=c><div id=w><div id=p tabindex=0 style='left:200px;top:0'></div><div id=q tabindex=0 style='left:200px;top:60px'></div></div></div>",
	({ c, p, q }) => {
		c.scrollTo(200,30); at();
		q.focus({preventScroll:true}); c.scrollTo(0,0); at();
		c.scrollTo(200,30); at();
		q.style.left='260px'; at();
		p.focus({preventScroll:true}); at();
		p.style.top='10px'; at();
	});

test("two areas at one place",
	"#c{scroll-snap-type:x mandatory} #w{position:relative;width:1000px;height:90px} #w>*{position:absolute;left:200px;width:50px;height:30px;scroll-snap-align:start}",
	"<div id=c><div id=w><div id=p tabindex=0 style='top:0'></div><div id=q tabindex=0 style='top:40px'></div></div></div>",
	({ c, p, q }) => {
		c.scrollLeft=150; at();
		p.style.left='300px'; at();
		p.style.left='200px'; q.style.left='300px'; at();
		q.focus({preventScroll:true}); p.style.left='300px'; at();
		p.style.left='500px'; at();
	});

test("nested areas at one place",
	"#c{scroll-snap-type:x mandatory} #w{width:1000px;height:90px} #p,#q{width:50px;height:30px;scroll-snap-align:start} #p{margin-left:200px}",
	"<div id=c><div id=w><div id=p><div id=q></div></div></div></div>",
	({ c, p, q }) => {
		c.scrollLeft=150; at();
		q.style.marginLeft='30px'; at();
		q.style.marginLeft='0'; p.style.width='500px'; at();
		q.style.marginLeft='300px'; at();
	});

test("fractional positions",
	"#c{scroll-snap-type:x mandatory;display:flex} #c>*{flex:none;width:75.5px;height:50px;scroll-snap-align:start}",
	"<div id=c><div></div><div></div><div></div><div></div></div>",
	({ c }) => {
		c.scrollLeft=70; at();
		c.scrollLeft=148; at();
		c.scrollBy(0.6,0); at();
		c.scrollLeft=10.7; at();
	});

test("out of view in the other axis",
	"#c{scroll-snap-type:x mandatory}" + scattered,
	"<div id=c><div id=w><div style='left:100px;top:0'></div><div style='left:300px;top:500px'></div></div></div>",
	({ c }) => {
		c.scrollTo(0,0); at();
		c.scrollTo(290,0); at();
		c.scrollTo(110,500); at();
		c.scrollTo(110,250); at();
	});

test("overflow auto",
	"#c{overflow:auto;scroll-snap-type:y mandatory} #c>*{height:60px;scroll-snap-align:end}",
	"<div id=c><div></div><div></div><div></div><div></div></div>",
	({ c }) => {
		c.scrollTop=1; at();
		c.scrollTop=30; at();
		c.scrollTop=60; at();
		c.scrollTop=500; at();
	});

test("scroll methods",
	"#c{scroll-snap-type:x mandatory;display:flex} #c>*{flex:none;width:100px;height:300px;scroll-snap-align:start}",
	"<div id=c><div></div><div></div><div></div></div>",
	({ c }) => {
		c.scroll(60,10); at();
		c.scroll({left:149}); at();
		c.scrollBy(); at();
		c.scrollBy({left:-60,top:5}); at();
		c.scrollBy({top:NaN,left:Infinity}); at();
		c.scrollTo({top:33}); at();
	});

test("multicol area fragments",
	"#c{scroll-snap-type:x mandatory} #w{columns:3;column-gap:0;width:300px;height:100px;column-fill:auto} #i{height:150px;margin-top:100px;scroll-snap-align:start} #w::before{content:'';display:block;height:100px}",
	oneArea,
	({ c, i }) => {
		c.scrollLeft=10; at();
		i.style.scrollSnapAlign='end'; at();
	});

// Focus decides between areas when the container snaps again, but does not make
// it snap.
test("focus alone does not snap",
	"#c{scroll-snap-type:both mandatory}" + scattered,
	"<div id=c><div id=w><div id=p tabindex=0 style='left:250px;top:50px;width:200px'></div><div id=q tabindex=0 style='left:250px;top:250px;width:150px;height:150px'></div></div></div>",
	({ c, p, q }) => {
		c.scrollTo(200,50); at();
		q.focus({preventScroll:true}); at();
		c.style.color='red'; at();
		p.style.width='201px'; at();
	});

// A container that comes back has not snapped to anything yet.
for (const [id, property, value] of [["c", "display", "none"], ["c", "display", "contents"], ["c", "overflow", "visible"],
	["c", "scrollSnapType", "none"], ["o", "display", "none"]]) {
	test("container with " + property + " " + value + " on " + id + " in between",
		"#c{scroll-snap-type:y mandatory;overflow-anchor:none} #c>*{height:80px;scroll-snap-align:start}",
		"<div id=o><div id=c><div id=p></div><div></div><div></div><div></div></div></div>",
		ids => {
			ids.c.scrollTop=80; at();
			ids[id].style[property]=value; at();
			ids.p.style.height='200px'; at();
			ids[id].style[property]=''; at();
		});
}

test("half a pixel right to left",
	"#c{scroll-snap-type:x mandatory;direction:rtl} #w{display:flow-root;width:301px;height:50px} #i{width:51px;height:50px;margin-right:75px;scroll-snap-align:center}",
	"<div id=c><div id=w><div id=i></div></div></div>",
	({ c, i }) => {
		c.scrollLeft=-60; at();
		i.style.marginRight='76px'; at();
	});

// With or without snapping, an offset is whole pixels.
for (const direction of ["ltr", "rtl"]) {
	test("whole pixels " + direction,
		"#c{direction:" + direction + "} #w{width:301px;height:301.5px}",
		"<div id=c><div id=w></div></div>",
		({ c }) => {
			const s = direction == "rtl" ? -1 : 1;
			for (let i=0;i<3;i++) { c.scrollBy(s*0.4,0.4); at(); }
			for (let i=0;i<3;i++) { c.scrollBy(s*0.6,0.6); at(); }
			for (const v of [50.4,50.5]) {
				c.scrollLeft=s*v; c.scrollTop=v; at();
				c.scrollTo(0,0); c.scrollTo(s*v,v); at();
				c.scrollTo(0,0); c.scrollBy(s*v,v); at();
			}
			c.scrollTo(s*1000,1000); at();
		});
}

test("scrollTo rounds before it snaps",
	"#c{scroll-snap-type:x mandatory;display:flex} #c>*{flex:none;width:100px;height:50px;scroll-snap-align:start}",
	"<div id=c><div></div><div></div><div></div></div>",
	({ c }) => {
		for (const v of [50,50.4]) {
			c.scrollLeft=v; at();
			c.scrollTo(v,0); at();
		}
	});

// A scroller that leaves the document starts again.
test("removed and back",
	"#c{scroll-snap-type:y mandatory} #c>*{height:80px;scroll-snap-align:start}",
	"<div id=o><div id=c><div id=p></div><div></div><div></div><div></div></div></div>",
	({ c, o, p }) => {
		for (const n of [c,o]) {
			const parent = n.parentNode;
			p.style.height=''; c.scrollTop=80; at();
			n.remove(); parent.append(n); at();
			p.style.height='200px'; at();
		}
	});

// An area without a height or a width still has a place; one without both is
// at the minimum scroll offset.
for (const direction of ["ltr", "rtl"]) {
	for (const size of ["20px,0", "0,20px", "0,0"]) {
		const [width, height] = size.split(",");
		test("area of " + size + " " + direction,
			"#c{scroll-snap-type:both mandatory;direction:" + direction + "}" + room +
				" #i{width:" + width + ";height:" + height + ";margin:200px;scroll-snap-align:start}",
			oneArea,
			({ c }) => {
				const s = direction == "rtl" ? -1 : 1;
				c.scrollTo(s*100,100); at();
				c.scrollTo(s*400,400); at();
			});
	}
}
test("area without a height in a transform",
	"#c{scroll-snap-type:y mandatory}" + room + " #w{transform:translateY(30px)} #i{margin:200px 0;scroll-snap-align:start}",
	oneArea,
	({ c }) => { c.scrollTop=100; at(); });

// An area or a scrollport is not smaller than nothing.
for (const align of ["start", "center", "end"]) {
	for (const margin of ["-30px", "-10px -30px -50px -25px"]) {
		test("scroll-margin " + margin + " " + align,
			"#c{scroll-snap-type:both mandatory}" + room +
				" #i{width:40px;height:40px;margin:200px;scroll-margin:" + margin + ";scroll-snap-align:" + align + "}",
			oneArea,
			({ c }) => { c.scrollTo(150,150); at(); });
	}
	for (const strictness of ["mandatory", "proximity"]) {
		test("scroll-padding larger than the scrollport " + strictness + " " + align,
			"#c{scroll-snap-type:both " + strictness + ";scroll-padding:80px 90px 50px 40px}" + room +
				" #i{width:40px;height:40px;margin:200px;scroll-snap-align:" + align + "}",
			oneArea,
			({ c }) => {
				for (const v of [100,120,130,150,160,170]) { c.scrollTo(v,v); at(); }
			});
	}
}
