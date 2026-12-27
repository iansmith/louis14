package layout

import (
	"fmt"
	"strings"
	"testing"
)

// Subgrids (LOU-692): geometry. The expected rects are getClientRects() of
// each element in Chrome 159 (feb46ee808abee961e9321277b70b55697d3f8ad),
// measured on these same pages.

const subgridStyle = `<style>
.grid, .s, .sc, .sr { display:grid }
.s, .sc { grid-template-columns:subgrid }
.s, .sr { grid-template-rows:subgrid }
i { display:inline-block; width:5px; height:10px }
</style>`

func TestSubgridGeometry(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want map[string][]fragRect
	}{
		{
			name: "eligibility: subgrid without a parent grid is none",
			src: `<div class=s id=g style="width:100px">
					<div id=a><i style="width:30px;height:20px"></i></div>
					<div id=b><i style="width:30px;height:10px"></i></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 100, 20}},
				"b": {{0, 20, 100, 10}},
				"g": {{0, 0, 100, 30}},
			},
		},
		{
			name: "eligibility: out-of-flow grid is not a subgrid",
			src: `<div class=grid style="position:relative; width:200px; height:100px; grid-template:40px 60px/50px 150px">
					<div class=s id=g style="position:absolute; grid-area:1/1/3/3">
						<div id=a><i style="width:30px;height:20px"></i></div>
						<div id=b><i style="width:30px;height:10px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 30, 20}},
				"b": {{0, 20, 30, 10}},
				"g": {{0, 0, 30, 30}},
			},
		},
		{
			name: "eligibility: layout or paint containment stops a subgrid",
			src: `<div class=grid style="width:200px; grid-template-columns:50px 150px">
					<div class=sc id=g style="contain:layout; grid-column:1/3">
						<div id=a><i style="width:30px;height:20px"></i></div>
						<div id=b><i style="width:30px;height:10px"></i></div></div>
					<div class=sc id=h style="contain:paint; grid-column:1/3">
						<div id=c><i style="width:30px;height:20px"></i></div>
						<div id=d><i style="width:30px;height:10px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 200, 20}},
				"b": {{0, 20, 200, 10}},
				"c": {{0, 30, 200, 20}},
				"d": {{0, 50, 200, 10}},
				"g": {{0, 0, 200, 30}},
				"h": {{0, 30, 200, 30}},
			},
		},
		{
			// place-self, width and height have no effect in a subgridded axis.
			name: "alignment: a subgridded axis always stretches",
			src: `<div class=grid style="width:200px; grid-template:40px 60px/50px 100px">
					<div class=s id=g style="grid-area:1/1/3/3; place-self:start end; width:10px; height:10px">
						<div id=a></div>
						<div id=b></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 50, 40}},
				"b": {{50, 0, 100, 40}},
				"g": {{0, 0, 150, 100}},
			},
		},
		{
			name: "lines: a parent line name is inherited",
			src: `<div class=grid style="width:200px; grid-template-columns:[x] 20px [x y] 40px [x z] 60px [w] 80px">
					<div class=sc id=g style="grid-column:2/5">
						<div id=a style="grid-area:1/z"><i></i></div>
						<div id=b style="grid-area:2/x"><i></i></div>
						<div id=c style="grid-area:2/z/auto/w"><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{60, 0, 60, 10}},
				"b": {{20, 10, 40, 10}},
				"c": {{60, 10, 60, 10}},
				"g": {{20, 0, 180, 20}},
			},
		},
		{
			name: "lines: a parent area is inherited, cut to the span",
			src: `<div class=grid style="width:200px; grid-template-columns:20px 40px 60px 80px; grid-template-areas:'p q q r'">
					<div class=sc id=g style="grid-column:3/5">
						<div id=a style="grid-column:q"><i></i></div>
						<div id=b style="grid-column:r"><i></i></div>
						<div id=c style="grid-column:p"><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{60, 0, 60, 10}},
				"b": {{120, 0, 80, 10}},
				"c": {{120, 10, 80, 10}},
				"g": {{60, 0, 140, 20}},
			},
		},
		{
			name: "lines: own names, extra ones dropped",
			src: `<div class=grid style="width:200px; grid-template-columns:20px 40px 60px 80px">
					<div class=grid id=g style="grid-column:1/5; grid-template-columns:subgrid [a] [b c] [d] [e] [f] [too-many]">
						<div id=a style="grid-column:c/e"><i></i></div>
						<div id=b style="grid-column:f"><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{20, 0, 100, 10}},
				"b": {{120, 0, 80, 10}},
				"g": {{0, 0, 200, 10}},
			},
		},
		{
			name: "lines: repeat(auto-fill) of names",
			src: `<div class=grid style="width:200px; grid-template-columns:20px 40px 60px 80px">
					<div class=grid id=g style="grid-column:1/5; grid-template-columns:subgrid [s] repeat(auto-fill, [a] [b]) [t]">
						<div id=a style="grid-column:b"><i></i></div>
						<div id=b style="grid-column:a 2"><i></i></div>
						<div id=c style="grid-column:t"><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{60, 0, 60, 10}},
				"b": {{120, 0, 80, 10}},
				"c": {{120, 10, 80, 10}},
				"g": {{0, 0, 200, 20}},
			},
		},
		{
			name: "lines: a parent's auto repeat that fits once",
			src: `<div class=grid style="width:190px; grid-template-columns:50px repeat(auto-fill, [a] 100px) [c] 40px">
					<div class=sc id=g style="grid-column:1/-1">
						<div id=a style="grid-column:a"><i></i></div>
						<div id=b style="grid-column:c"><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{50, 0, 100, 10}},
				"b": {{150, 0, 40, 10}},
				"g": {{0, 0, 190, 10}},
			},
		},
		{
			// Chrome 159 moves the names after an auto repeat by its tracks in
			// the subgrid's own direction, so b is not in the last track.
			name: "lines: a parent's auto repeat in a right-to-left subgrid",
			src: `<div class=grid style="width:190px; grid-template-columns:50px repeat(auto-fill, [a] 100px) [c] 40px">
					<div class=sc id=g style="direction:rtl; grid-column:1/-1">
						<div id=a style="grid-column:a"><i></i></div>
						<div id=b style="grid-column:c"><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 50, 10}},
				"b": {{0, 10, 50, 10}},
				"g": {{0, 0, 190, 20}},
			},
		},
		{
			name: "lines: a contained grid does not join its parent",
			src: `<div class=grid style="width:200px; grid-template-columns:20px [m] 40px 60px 80px">
					<div class=grid id=g style="contain:layout; grid-column:1/5; grid-template-columns:subgrid [a] [b]">
						<div id=a style="grid-column:m"><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{97.5, 0, 102.5, 10}},
				"g": {{0, 0, 200, 10}},
			},
		},
		{
			name: "lines: names in a right-to-left subgrid",
			src: `<div class=grid style="width:200px; grid-template-columns:[a] 20px [b] 40px [c] 60px [d] 80px [e]">
					<div class=sc id=g style="grid-column:2/5; direction:rtl">
						<div id=a style="grid-area:1/d"><i></i></div>
						<div id=b style="grid-area:2/1"><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{60, 0, 60, 10}},
				"b": {{120, 10, 80, 10}},
				"g": {{20, 0, 180, 20}},
			},
		},
		{
			name: "lines: names in an orthogonal subgrid",
			src: `<div class=grid style="width:200px; grid-template:[r] 20px [s] 30px [t] 40px/[a] 20px [b] 40px [c] 60px">
					<div class=s id=g style="grid-area:1/1/4/4; writing-mode:vertical-rl">
						<div id=a style="grid-column:s; grid-row:b"></div>
						<div id=b style="grid-column:1; grid-row:1"></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{20, 20, 40, 30}},
				"b": {{60, 0, 60, 20}},
				"g": {{0, 0, 120, 90}},
			},
		},
		{
			name: "auto placement: columns are not extended",
			src: `<div class=grid style="width:200px; grid-template-columns:20px 40px 60px 80px">
					<div class=sc id=g style="grid-column:2/4">
						<div id=a><i></i></div>
						<div id=b><i style="width:5px;height:11px"></i></div>
						<div id=c><i style="width:5px;height:12px"></i></div>
						<div id=d style="grid-column:5"><i style="width:5px;height:13px"></i></div>
						<div id=e style="grid-column:span 4"><i style="width:5px;height:14px"></i></div>
						<div id=f style="grid-column:2/span 3"><i style="width:5px;height:15px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{20, 0, 40, 11}},
				"b": {{60, 0, 60, 11}},
				"c": {{20, 11, 40, 13}},
				"d": {{60, 11, 60, 13}},
				"e": {{20, 24, 100, 14}},
				"f": {{60, 38, 60, 15}},
				"g": {{20, 0, 100, 53}},
			},
		},
		{
			name: "auto placement: rows are not extended",
			src: `<div class=grid style="width:200px; grid-template:20px 40px 60px 80px/200px">
					<div class=sr id=g style="grid-row:2/4">
						<div id=a><i style="width:5px;height:5px"></i></div>
						<div id=b><i style="width:5px;height:5px"></i></div>
						<div id=c><i style="width:5px;height:5px"></i></div>
						<div id=d style="grid-row:7"><i style="width:5px;height:5px"></i></div>
						<div id=e style="grid-row:span 4"><i style="width:5px;height:5px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 20, 200, 40}},
				"b": {{0, 60, 200, 60}},
				"c": {{0, 60, 200, 60}},
				"d": {{0, 60, 200, 60}},
				"e": {{0, 60, 200, 60}},
				"g": {{0, 20, 200, 100}},
			},
		},
		{
			name: "auto placement: both axes, column flow, dense",
			src: `<div class=grid style="width:200px; grid-template:20px 40px/80px 120px">
					<div class=s id=g style="grid-area:1/1/3/3; grid-auto-flow:column dense">
						<div id=a></div>
						<div id=b></div>
						<div id=c></div>
						<div id=d style="grid-row:3"></div>
						<div id=e></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 80, 20}},
				"b": {{0, 20, 80, 40}},
				"c": {{80, 0, 120, 20}},
				"d": {{80, 20, 120, 40}},
				"e": {{80, 0, 120, 20}},
				"g": {{0, 0, 200, 60}},
			},
		},
		{
			// css-grid-2 gives an auto-placed subgrid the span of its
			// line name list (3 tracks here). Chrome 159 gives it one track:
			// GridLineResolver::SpanSizeFromPositions returns 1 for auto / auto.
			name: "auto placement: an auto-placed subgrid spans one track",
			src: `<div class=grid style="width:200px; grid-template-columns:20px 40px 60px 80px">
					<div class=grid id=g style="grid-template-columns:subgrid [a] [b] [c]">
						<div id=a><i></i></div>
						<div id=b><i></i></div></div>
					<div class=sc id=h style="grid-column:span 2">
						<div id=c><i></i></div>
						<div id=d><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 20, 10}},
				"b": {{0, 10, 20, 10}},
				"c": {{20, 0, 40, 20}},
				"d": {{60, 0, 60, 20}},
				"g": {{0, 0, 20, 20}},
				"h": {{20, 0, 100, 20}},
			},
		},
		{
			// Half the difference of the gaps goes to each inner track edge.
			name: "tracks: a subgrid's own gap, larger, smaller, equal and a percentage",
			src: `<div class=grid style="width:360px; column-gap:20px; grid-template-columns:repeat(3,100px)">
					<div class=sc id=g style="grid-column:1/4; column-gap:40px">
						<div id=a><i></i></div>
						<div id=b><i></i></div>
						<div id=c><i></i></div></div>
					<div class=sc id=h style="grid-column:1/4; column-gap:4px">
						<div id=d><i></i></div>
						<div id=e><i></i></div>
						<div id=f><i></i></div></div>
					<div class=sc id=k style="grid-column:1/4; column-gap:20px">
						<div id=l><i></i></div>
						<div id=m><i></i></div></div>
					<div class=sc id=n style="grid-column:1/4; column-gap:10%">
						<div id=o><i></i></div>
						<div id=p><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 90, 10}},
				"b": {{130, 0, 80, 10}},
				"c": {{250, 0, 90, 10}},
				"d": {{0, 10, 108, 10}},
				"e": {{112, 10, 116, 10}},
				"f": {{232, 10, 108, 10}},
				"g": {{0, 0, 340, 10}},
				"h": {{0, 10, 340, 10}},
				"k": {{0, 20, 340, 10}},
				"l": {{0, 20, 100, 10}},
				"m": {{120, 20, 100, 10}},
				"n": {{0, 30, 340, 10}},
				"o": {{0, 30, 93, 10}},
				"p": {{127, 30, 86, 10}},
			},
		},
		{
			name: "tracks: row gap with margin, border and padding",
			src: `<div class=grid style="width:100px; row-gap:10px; grid-template-rows:60px 60px 60px">
					<div class=sr id=g style="grid-row:1/4; margin:1px 0 2px; border:solid; border-width:3px 0 4px; padding:5px 0 6px; row-gap:30px">
						<div id=a></div>
						<div id=b></div>
						<div id=c></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 9, 100, 41}},
				"b": {{0, 80, 100, 40}},
				"c": {{0, 150, 100, 38}},
				"g": {{0, 1, 100, 197}},
			},
		},
		{
			name: "tracks: right-to-left subgrid with uneven edges",
			src: `<div class=grid style="width:360px; column-gap:10px; grid-template-columns:50px 100px 190px">
					<div class=sc id=g style="grid-column:1/4; direction:rtl; padding-left:7px; border-right:3px solid; margin-left:2px; column-gap:16px">
						<div id=a><i></i></div>
						<div id=b><i></i></div>
						<div id=c><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{173, 0, 184, 10}},
				"b": {{63, 0, 94, 10}},
				"c": {{9, 0, 38, 10}},
				"g": {{2, 0, 358, 10}},
			},
		},
		{
			name: "tracks: left-to-right subgrid in a right-to-left grid",
			src: `<div class=grid style="direction:rtl; width:360px; column-gap:10px; grid-template-columns:50px 100px 190px">
					<div class=sc id=g style="grid-column:1/4; direction:ltr; padding-left:7px; column-gap:0">
						<div id=a><i></i></div>
						<div id=b><i></i></div>
						<div id=c><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{7, 0, 188, 10}},
				"b": {{195, 0, 110, 10}},
				"c": {{305, 0, 55, 10}},
				"g": {{0, 0, 360, 10}},
			},
		},
		{
			name: "tracks: orthogonal subgrid",
			src: `<div class=grid style="width:200px; gap:4px 10px; grid-template:20px 30px 40px/50px 60px 70px">
					<div class=s id=g style="grid-area:1/1/4/4; writing-mode:vertical-rl; padding:1px 2px 3px 5px">
						<div id=a></div>
						<div id=b></div>
						<div id=c></div>
						<div id=d></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{130, 1, 68, 19}},
				"b": {{130, 24, 68, 30}},
				"c": {{130, 58, 68, 37}},
				"d": {{60, 1, 60, 19}},
				"g": {{0, 0, 200, 98}},
			},
		},
		{
			name: "tracks: nested subgrids",
			src: `<div class=grid style="width:400px; column-gap:10px; grid-template-columns:repeat(4,92.5px)">
					<div class=sc id=g style="grid-column:1/5; padding:0 5px; column-gap:20px">
						<div id=a><i></i></div>
						<div class=sc id=h style="grid-column:2/5; padding-left:7px">
							<div id=b><i></i></div>
							<div id=c><i></i></div>
							<div class=sc id=k style="column-gap:0">
								<div id=d><i></i></div></div></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{5, 0, 82.5, 10}},
				"b": {{114.5, 0, 75.5, 10}},
				"c": {{210, 0, 82.5, 10}},
				"d": {{312.5, 0, 82.5, 10}},
				"g": {{0, 0, 400, 10}},
				"h": {{107.5, 0, 287.5, 10}},
				"k": {{312.5, 0, 82.5, 10}},
			},
		},
		{
			name: "tracks: a standalone axis of a subgrid",
			src: `<div class=grid style="width:200px; grid-template:100px 50px/60px 140px">
					<div class=grid id=g style="grid-area:1/1/3/3; grid-template:30px 1fr/subgrid; align-content:end">
						<div id=a></div>
						<div id=b></div>
						<div id=c></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 60, 30}},
				"b": {{60, 0, 140, 30}},
				"c": {{0, 30, 60, 120}},
				"g": {{0, 0, 200, 150}},
			},
		},
		{
			name: "sizing: rows sized by the items of a subgrid",
			src: `<div class=grid style="width:200px; grid-template-columns:100px 100px">
					<div class=sr id=g style="grid-row:1/4">
						<div id=a><i></i></div>
						<div id=b><i style="width:5px;height:25px"></i></div>
						<div id=c><i style="width:5px;height:15px"></i></div></div>
					<div class=sr id=h style="grid-row:1/4">
						<div id=d><i style="width:5px;height:20px"></i></div>
						<div id=e><i style="width:5px;height:5px"></i></div>
						<div id=f><i style="width:5px;height:5px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 100, 20}},
				"b": {{0, 20, 100, 25}},
				"c": {{0, 45, 100, 15}},
				"d": {{100, 0, 100, 20}},
				"e": {{100, 20, 100, 25}},
				"f": {{100, 45, 100, 15}},
				"g": {{0, 0, 100, 60}},
				"h": {{100, 0, 100, 60}},
			},
		},
		{
			name: "sizing: spanning items of subgrids share out their size",
			src: `<div class=grid style="width:200px; row-gap:6px; grid-template-columns:100px 100px">
					<div class=sr id=g style="grid-row:1/4; row-gap:10px; padding:3px 0 5px">
						<div id=a style="grid-row:1/3"><i style="width:5px;height:60px"></i></div>
						<div id=c><i style="width:5px;height:15px"></i></div></div>
					<div id=d><i style="width:5px;height:20px"></i></div>
					<div id=e><i style="width:5px;height:5px"></i></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 3, 100, 60}},
				"c": {{0, 73, 100, 15}},
				"d": {{100, 0, 100, 37}},
				"e": {{100, 43, 100, 22}},
				"g": {{0, 0, 100, 93}},
			},
		},
		{
			name: "sizing: padding of an empty subgrid grows auto tracks",
			src: `<div class=grid style="width:200px">
					<div class=sr id=g style="padding:11px 0 17px; margin-bottom:2px"></div>
					<div id=a><i style="width:5px;height:5px"></i></div>
					<div class=sr id=h style="grid-row:span 2; padding:9px 0 21px"></div>
					<div id=b><i style="width:5px;height:5px"></i></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 30, 200, 5}},
				"b": {{0, 65, 200, 5}},
				"g": {{0, 0, 200, 28}},
				"h": {{0, 35, 200, 30}},
			},
		},
		{
			name: "sizing: columns sized by a column subgrid",
			src: `<div class=grid id=r style="width:max-content; column-gap:10px; grid-template-columns:auto auto auto">
					<div class=sc id=g style="grid-column:1/4; padding:0 8px 0 4px; column-gap:14px">
						<div id=a><i style="width:30px;height:10px"></i></div>
						<div id=b><i style="width:50px;height:10px"></i></div>
						<div id=c><i style="width:20px;height:10px"></i></div></div>
					<div id=d><i style="width:10px;height:10px"></i></div>
					<div id=e style="grid-column:2/4"><i style="width:90px;height:10px"></i></div></div>`,
			want: map[string][]fragRect{
				"a": {{4, 0, 30, 10}},
				"b": {{48, 0, 50, 10}},
				"c": {{112, 0, 20, 10}},
				"d": {{0, 10, 36, 10}},
				"e": {{46, 10, 94, 10}},
				"g": {{0, 0, 140, 10}},
				"r": {{0, 0, 140, 20}},
			},
		},
		{
			name: "sizing: min-content and fit-content parents",
			src: `<div class=grid id=r style="width:min-content; grid-template-columns:auto minmax(0,1fr)">
					<div class=sc id=g style="grid-column:1/3">
						<div id=a><i style="width:30px;height:10px"></i><i style="width:30px;height:10px"></i></div>
						<div id=b><i style="width:50px;height:10px"></i></div></div></div>
				<div class=grid id=q style="float:left; grid-template-columns:1fr 2fr">
					<div class=sc id=h style="grid-column:1/3">
						<div id=c><i style="width:30px;height:10px"></i><i style="width:30px;height:10px"></i></div>
						<div id=d><i style="width:50px;height:10px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 30, 20}},
				"b": {{30, 0, 0, 20}},
				"c": {{0, 20, 60, 10}},
				"d": {{60, 20, 120, 10}},
				"g": {{0, 0, 30, 20}},
				"h": {{0, 20, 180, 10}},
				"q": {{0, 20, 180, 10}},
				"r": {{0, 0, 30, 20}},
			},
		},
		{
			name: "sizing: subgridded rows with auto columns",
			src: `<div class=grid style="width:200px; grid-template-columns:auto 1fr">
					<div class=sr id=g style="grid-row:1/3; grid-template-columns:auto auto">
						<div id=a><i style="width:20px;height:10px"></i></div>
						<div id=b><i style="width:30px;height:30px"></i></div>
						<div id=c><i style="width:40px;height:20px"></i></div></div>
					<div id=d><i style="width:10px;height:40px"></i></div>
					<div id=e><i style="width:10px;height:5px"></i></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 40, 40}},
				"b": {{40, 0, 30, 40}},
				"c": {{0, 40, 40, 20}},
				"d": {{70, 0, 130, 40}},
				"e": {{70, 40, 130, 20}},
				"g": {{0, 0, 70, 60}},
			},
		},
		{
			name: "sizing: rows of an item measured at its own subgrid's columns",
			src: `<div class=grid style="width:200px; grid-template-columns:200px">
					<div class=sr id=g style="grid-row:1/3; grid-template-columns:45px 65px">
						<div id=a><i style="width:20px;height:10px"></i><i style="width:20px;height:10px"></i><i style="width:20px;height:10px"></i></div>
						<div id=b><i style="width:20px;height:10px"></i><i style="width:20px;height:10px"></i><i style="width:20px;height:10px"></i><i style="width:20px;height:10px"></i></div>
						<div id=c><i style="width:20px;height:10px"></i><i style="width:20px;height:10px"></i><i style="width:20px;height:10px"></i><i style="width:20px;height:10px"></i><i style="width:20px;height:10px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 45, 20}},
				"b": {{45, 0, 65, 20}},
				"c": {{0, 20, 45, 30}},
				"g": {{0, 0, 200, 50}},
			},
		},
		{
			name: "sizing: orthogonal subgrids",
			src: `<div class=grid id=r style="width:max-content; grid-template:auto auto/auto auto">
					<div class=s id=g style="grid-area:1/1/3/3; writing-mode:vertical-lr; padding:1px 2px 3px 4px">
						<div id=a><i style="width:10px;height:20px"></i></div>
						<div id=b><i style="width:30px;height:15px"></i></div>
						<div id=c><i style="width:25px;height:35px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{4, 1, 30, 35}},
				"b": {{4, 36, 30, 15}},
				"c": {{34, 1, 25, 35}},
				"g": {{0, 0, 61, 54}},
				"r": {{0, 0, 61, 54}},
			},
		},
		{
			name: "sizing: nested subgrids add up their edges",
			src: `<div class=grid id=r style="width:max-content; grid-template-columns:auto auto">
					<div class=s id=g style="grid-area:1/1/3/3; padding:1px 2px 3px 4px">
						<div class=s id=h style="grid-area:1/1/3/3; margin:5px 6px 7px 8px">
							<div id=a><i style="width:10px;height:20px"></i></div>
							<div id=b><i style="width:30px;height:15px"></i></div>
							<div id=c><i style="width:25px;height:35px"></i></div></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{12, 6, 25, 20}},
				"b": {{37, 6, 30, 20}},
				"c": {{12, 26, 25, 35}},
				"g": {{0, 0, 75, 71}},
				"h": {{12, 6, 55, 55}},
				"r": {{0, 0, 75, 71}},
			},
		},
		{
			name: "sizing: flexible rows with subgrid items",
			src: `<div class=grid id=r style="width:100px; height:150px; grid-template-rows:1fr 2fr auto">
					<div class=sr id=g style="grid-row:1/4">
						<div id=a><i style="width:5px;height:60px"></i></div>
						<div id=b><i></i></div>
						<div id=c><i style="width:5px;height:25px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 100, 60}},
				"b": {{0, 60, 100, 65}},
				"c": {{0, 125, 100, 25}},
				"g": {{0, 0, 100, 150}},
				"r": {{0, 0, 100, 150}},
			},
		},
		{
			name: "sizing: flexible columns in a fixed-width row subgrid",
			src: `<div class=grid id=r style="width:300px; grid-template-columns:max-content 1fr; justify-items:start">
					<div class=sr id=g style="grid-row:1/3; width:70px; grid-template-columns:1fr 1fr">
						<div id=a><i style="width:20px;height:10px"></i></div>
						<div id=b><i style="width:20px;height:30px"></i></div></div>
					<div id=d><i style="width:10px;height:40px"></i></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 35, 40}},
				"b": {{35, 0, 35, 40}},
				"d": {{70, 0, 10, 40}},
				"g": {{0, 0, 70, 40}},
				"r": {{0, 0, 300, 40}},
			},
		},
		{
			name: "baselines: a subgrid's item and the subgrid's sibling",
			src: `<div class=grid style="width:210px; align-items:baseline; grid-template-columns:repeat(3,auto)">
					<div id=a style="padding-top:20px"><i style="width:10px;height:10px"></i></div>
					<div class=grid id=g style="grid-column:2/4; grid-template:subgrid/auto auto; align-items:baseline">
						<div id=b><i style="width:10px;height:12px"></i></div>
						<div id=c style="padding-bottom:9px"><i style="width:10px;height:40px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 10, 70, 30}},
				"b": {{70, 28, 70, 12}},
				"c": {{140, 0, 70, 49}},
				"g": {{70, 0, 140, 49}},
			},
		},
		{
			name: "baselines: with subgrid padding, first and last",
			src: `<div class=grid style="width:200px; grid-template:auto 80px/repeat(2,auto)">
					<div id=a style="align-self:baseline; padding-top:5px"><i style="width:10px;height:10px"></i></div>
					<div class=sr id=g style="padding:13px 0 6px; align-items:baseline">
						<div id=b><i style="width:10px;height:12px"></i></div></div>
					<div id=c style="align-self:last baseline"><i style="width:10px;height:15px"></i></div>
					<div class=sr id=h style="padding:3px 0 6px; align-items:last baseline">
						<div id=d><i style="width:10px;height:30px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 10, 100, 15}},
				"b": {{100, 13, 100, 12}},
				"c": {{0, 90, 100, 15}},
				"d": {{100, 75, 100, 30}},
				"g": {{100, 0, 100, 31}},
				"h": {{100, 31, 100, 80}},
			},
		},
		{
			name: "baselines: in the standalone axis of a subgrid",
			src: `<div class=grid style="width:200px; grid-template-columns:100px 100px">
					<div class=sc id=g style="grid-column:1/3; align-items:baseline">
						<div id=a style="padding-top:7px"><i style="width:10px;height:10px"></i></div>
						<div id=b><i style="width:10px;height:30px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 13, 100, 17}},
				"b": {{100, 0, 100, 30}},
				"g": {{0, 0, 200, 30}},
			},
		},
		// Chrome 159 sizes a subgrid's tracks with an item that has a percentage
		// size falling back from its baseline, but places the item without the
		// fallback, against the shared baseline of the other items.
		{
			name: "baselines: an item with a percentage size in the standalone axis",
			src: `<div class=grid><div class=sc id=b style="align-items:baseline">
					<div id=c style="grid-area:1/1; border:1px solid; height:50%"></div>
					<div id=d style="grid-area:1/1; height:20px"></div></div></div>`,
			want: map[string][]fragRect{
				"b": {{0, 0, 800, 20}},
				"c": {{0, 8, 800, 12}},
				"d": {{0, 0, 800, 20}},
			},
		},
		{
			name: "baselines: last, an item with a percentage size in the standalone axis",
			src: `<div class=grid><div class=sc id=b style="align-items:last baseline">
					<div id=c style="grid-area:1/1; border:1px solid; height:50%"></div>
					<div id=d style="grid-area:1/1; height:20px; padding-bottom:7px"><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"b": {{0, 0, 800, 27}},
				"c": {{0, -5.5, 800, 15.5}},
				"d": {{0, 0, 800, 27}},
			},
		},
		{
			name: "baselines: an item with a percentage size in a vertical standalone axis",
			src: `<div class=grid style="writing-mode:vertical-rl"><div class=sr id=b style="justify-items:baseline">
					<div id=c style="grid-area:1/1; border:1px solid; height:50%"></div>
					<div id=d style="grid-area:1/1; height:20px"></div></div></div>`,
			want: map[string][]fragRect{
				"b": {{0, 0, 2, 20}},
				"c": {{0, 4, 2, 12}},
				"d": {{0, 0, 2, 20}},
			},
		},
		{
			name: "layout: percentage heights in a subgrid",
			src: `<div class=grid style="width:200px; height:200px; row-gap:20px; grid-template-rows:1fr 1fr">
					<div class=sr id=g style="grid-row:1/3; padding:10px 0; row-gap:40px">
						<div id=a style="height:50%"></div>
						<div id=b>
							<div id=c style="height:100%"></div></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 10, 200, 35}},
				"b": {{0, 120, 200, 70}},
				"c": {{0, 120, 200, 70}},
				"g": {{0, 0, 200, 200}},
			},
		},
		{
			name: "layout: a relative subgrid and its out-of-flow item",
			src: `<div class=grid style="width:200px; grid-template:40px 60px/50px 60px 90px">
					<div class=s id=g style="position:relative; grid-area:1/2/3/4; padding:3px">
						<div id=a style="position:absolute; inset:0; grid-area:2/2"></div>
						<div id=b style="position:absolute; inset:0"></div>
						<div id=c style="position:absolute; grid-column:2; width:5px; height:5px"></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{110, 40, 90, 60}},
				"b": {{50, 0, 150, 100}},
				"c": {{110, 0, 5, 5}},
				"g": {{50, 0, 150, 100}},
			},
		},
		{
			name: "layout: a subgrid keeps auto-fit tracks",
			src: `<div class=grid style="width:240px; grid-template-columns:repeat(auto-fit,minmax(60px,1fr))">
					<div class=sc id=g style="grid-column:1/-1">
						<div id=a><i></i></div>
						<div id=b><i></i></div>
						<div id=c><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 60, 10}},
				"b": {{60, 0, 60, 10}},
				"c": {{120, 0, 60, 10}},
				"g": {{0, 0, 240, 10}},
			},
		},
		{
			name: "fragmentation: a subgrid breaks with its parent's rows",
			src: inColumns(3, `<div class=grid id=r style="grid-template-rows:80px 80px 60px; row-gap:10px">
					<div class=sr id=g style="grid-row:1/4; padding:4px 0; row-gap:20px">
						<div id=a></div>
						<div id=b></div>
						<div id=c></div></div></div>`),
			want: map[string][]fragRect{
				"a": {{0, 4, 100, 71}},
				"b": {{0, 95, 100, 25}, {100, 0, 100, 45}},
				"c": {{100, 65, 100, 51}},
				"g": {{0, 0, 100, 120}, {100, 0, 100, 120}},
				"r": {{0, 0, 100, 120}, {100, 0, 100, 120}},
			},
		},
		{
			name: "fragmentation: auto rows sized by a subgrid",
			src: inColumns(3, `<div class=grid id=r style="grid-template-columns:1fr 1fr">
					<div class=s id=g style="grid-area:1/1/4/3">
						<div id=a><i style="width:5px;height:70px"></i></div>
						<div id=b><i style="width:5px;height:20px"></i></div>
						<div id=c><i style="width:5px;height:80px"></i></div>
						<div id=d><i style="width:5px;height:30px"></i></div>
						<div id=e><i style="width:5px;height:60px"></i></div></div></div>`),
			want: map[string][]fragRect{
				"a": {{0, 0, 50, 70}},
				"b": {{50, 0, 50, 70}},
				"c": {{100, 0, 50, 80}},
				"d": {{150, 0, 50, 80}},
				"e": {{200, 0, 50, 60}},
				"g": {{0, 0, 100, 120}, {100, 0, 100, 120}, {200, 0, 100, 60}},
				"r": {{0, 0, 100, 120}, {100, 0, 100, 90}, {200, 0, 100, 0}},
			},
		},
		{
			name: "sizing: a grid with subgrid tracks that is no subgrid",
			src: `<div class=sc id=a style="width:max-content"><div id=b><i></i><i></i></div>
					<div id=c style="padding:0 9px"></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 18, 10}},
				"b": {{0, 0, 18, 10}},
				"c": {{0, 10, 18, 0}},
			},
		},
		{
			name: "sizing: the same, in flow and shrunk",
			src: `<div class=s id=a style="width:200px; height:90px; justify-content:start">
					<div id=b><i></i><i></i></div><div id=c style="padding:4px"></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 200, 90}},
				"b": {{0, 0, 8, 51}},
				"c": {{0, 51, 8, 39}},
			},
		},
		{
			name: "tracks: distributed space around definite and auto rows",
			src: `<div class=grid id=a style="height:200px; grid-template-rows:30px auto 20px; align-content:space-between">
					<div class=sr id=b style="grid-row:1/4"><div id=c></div><div id=d><i></i></div>
					<div id=e></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 200}},
				"b": {{0, 0, 800, 200}},
				"c": {{0, 0, 800, 30}},
				"d": {{0, 100, 800, 10}},
				"e": {{0, 180, 800, 20}},
			},
		},
		{
			name: "sizing: margins of a subgrid in its standalone axis",
			src: `<div class=grid id=a style="grid-template-columns:auto auto; justify-items:start; width:200px">
					<div class=sr id=b style="margin:1px 8px 3px 6px"><div id=c><i></i><i></i></div></div>
					<div class=sr id=d style="justify-self:stretch; margin:2px 5px">
					<div id=e><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 200, 14}},
				"b": {{6, 1, 10, 10}},
				"c": {{6, 1, 10, 10}},
				"d": {{109.5, 2, 85.5, 10}},
				"e": {{109.5, 2, 85.5, 10}},
			},
		},
		{
			name: "tracks: a subgrid narrower than its padding",
			src: `<div class=grid style="grid-template-columns:10px"><div class=sc id=a style="padding:0 8px">
					<div id=b><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 10, 10}},
				"b": {{8, 0, 0, 10}},
			},
		},
		{
			name: "layout: an out-of-flow item in a subgrid narrower than its padding",
			src: `<div class=grid style="grid-template-columns:10px">
					<div class=sc id=a style="position:relative; padding:0 8px; border:1px solid">
					<div id=b style="position:absolute; inset:0"><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 10, 2}},
				"b": {{1, 1, 8, 0}},
			},
		},
		{
			name: "baselines: a right-to-left standalone axis",
			src: `<div class=grid id=a style="direction:rtl; justify-items:start">
					<div class=sr id=b style="justify-items:baseline"><div id=c><i></i><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 10}},
				"b": {{790, 0, 10, 10}},
				"c": {{790, 0, 10, 10}},
			},
		},
		{
			name: "baselines: a right-to-left standalone axis, last",
			src: `<div class=grid id=a style="direction:rtl; justify-items:start">
					<div class=sr id=b style="justify-items:last baseline">
					<div id=c><i></i><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 10}},
				"b": {{790, 0, 10, 10}},
				"c": {{790, 0, 10, 10}},
			},
		},
		{
			name: "baselines: a shrunk grid around one",
			src: `<div id=a style="direction:rtl; width:max-content"><div class=grid id=b><div class=sr id=c>
					<div id=d style="justify-self:baseline"><i></i><i></i></div></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 10, 10}},
				"b": {{0, 0, 10, 10}},
				"c": {{0, 0, 10, 10}},
				"d": {{0, 0, 10, 10}},
			},
		},
		{
			name: "baselines: a column subgrid in a baseline-aligned row",
			src: `<div class=grid id=a style="align-items:baseline">
					<div class=sc id=b style="grid-area:2/1/3/2; grid-template-rows:30px; align-items:baseline">
					<div id=c style="height:10px"></div></div>
					<div class=grid id=d style="grid-area:2/1/3/2; grid-template-rows:30px"></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 30}},
				"b": {{0, 20, 800, 30}},
				"c": {{0, 20, 800, 10}},
				"d": {{0, 0, 800, 30}},
			},
		},
		{
			name: "baselines: a block in the same row",
			src: `<div class=grid id=a style="align-items:baseline">
					<div class=sc id=b style="grid-area:2/1/3/2; grid-template-rows:30px; align-items:baseline">
					<div id=c style="height:10px"></div></div>
					<div id=d style="grid-area:2/1/3/2; height:30px"></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 30}},
				"b": {{0, 20, 800, 30}},
				"c": {{0, 20, 800, 10}},
				"d": {{0, 0, 800, 30}},
			},
		},
		{
			name: "baselines: last, in an orthogonal row subgrid",
			src: `<div class=grid id=a><div class=sr id=b style="writing-mode:vertical-lr">
					<div id=c style="align-self:last baseline"></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 0}},
				"b": {{0, 0, 800, 0}},
				"c": {{400, 0, 0, 0}},
			},
		},
		{
			name: "baselines: last, of an item with margins in an orthogonal subgrid",
			src: `<div class=grid id=a><div class=sc id=b style="writing-mode:vertical-lr">
					<div id=c style="margin:-3px 0; justify-self:last baseline"></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 0}},
				"b": {{0, 0, 800, 0}},
				"c": {{0, 0, 800, 0}},
			},
		},
		{
			name: "baselines: last, in an orthogonal subgrid with a margin",
			src: `<div class=grid id=a><div class=sc id=b style="writing-mode:vertical-lr; margin:0 0 9px 0">
					<div id=c style="justify-self:last baseline"></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 9}},
				"b": {{0, 0, 800, 0}},
				"c": {{0, 9, 800, 0}},
			},
		},
		{
			name: "baselines: last, in an orthogonal subgrid with padding",
			src: `<div class=grid id=a>
					<div class=sc id=b style="writing-mode:vertical-lr; padding:1px 6px 4px 8px; justify-items:last baseline">
					<div id=c></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 5}},
				"b": {{0, 0, 800, 5}},
				"c": {{8, 4, 786, 0}},
			},
		},
		{
			name: "baselines: first, in an orthogonal vertical-rl subgrid",
			src: `<div class=grid id=a><div class=sc id=b style="writing-mode:vertical-rl">
					<div id=c style="justify-self:baseline"><i></i><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 15}},
				"b": {{0, 0, 800, 15}},
				"c": {{0, 0, 800, 15}},
			},
		},
		{
			name: "baselines: in an orthogonal subgrid of a fixed row",
			src: `<div class=grid id=a style="grid-template-rows:minmax(0,1fr) 71px">
					<div class=sc id=b style="grid-area:2/1/3/2; writing-mode:vertical-lr; justify-items:baseline">
					<div id=c></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 71}},
				"b": {{0, 0, 800, 71}},
				"c": {{0, 35.5, 800, 0}},
			},
		},
		{
			name: "baselines: last, in nested orthogonal subgrids",
			src: `<div class=grid id=a><div class=sc id=b style="writing-mode:vertical-rl"><div class=sc id=c>
					<div id=d style="margin:0 0 9px 0; justify-self:last baseline"></div></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 9}},
				"b": {{0, 0, 800, 9}},
				"c": {{0, 0, 800, 9}},
				"d": {{0, 9, 800, 0}},
			},
		},
		{
			name: "baselines: first, in nested orthogonal subgrids",
			src: `<div class=grid id=a style="grid-template-rows:30px">
					<div class=sc id=b style="writing-mode:vertical-lr">
					<div class=sc id=c style="justify-items:baseline"><div id=d></div></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 30}},
				"b": {{0, 0, 800, 30}},
				"c": {{0, 0, 800, 30}},
				"d": {{0, 15, 800, 0}},
			},
		},
		{
			name: "baselines: orthogonal, around a nested subgrid of the other axis",
			src: `<div class=grid id=a style="grid-template-rows:30px; grid-template-columns:50px 60px">
					<div class=grid id=b style="grid-column:1/3; writing-mode:vertical-lr; grid-template:subgrid/subgrid; justify-items:baseline">
					<div class=sr id=c><i></i></div>
					<div class=sr id=d style="grid-area:2/1/3/2; grid-template-columns:12px"><i style="height:17px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 30}},
				"b": {{0, 0, 110, 30}},
				"c": {{0, 10, 50, 10}},
				"d": {{50, 9, 60, 12}},
			},
		},
		{
			name: "baselines: last, orthogonal, around nested subgrids with margins",
			src: `<div class=grid id=a>
					<div class=sc id=b style="writing-mode:vertical-rl; justify-items:last baseline">
					<div class=sr id=c style="grid-template-columns:12px; margin:3px"><i></i></div>
					<div class=sr id=d style="grid-template-columns:22px"><i style="height:17px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 22}},
				"b": {{0, 0, 800, 22}},
				"c": {{400, 5, 397, 12}},
				"d": {{0, 0, 397, 22}},
			},
		},
		{
			name: "baselines: orthogonal, around subgrids of the same axis",
			src: `<div class=grid id=a><div class=sc id=b style="writing-mode:vertical-rl; align-items:baseline">
					<div class=sc id=c style="margin:3px"><i></i></div>
					<div class=sc id=d><i style="height:17px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 17}},
				"b": {{0, 0, 800, 17}},
				"c": {{792, 3, 5, 11}},
				"d": {{392, 0, 5, 17}},
			},
		},
		{
			name: "sizing: flexible rows and an orthogonal subgrid",
			src: `<div class=grid id=a style="grid-template-columns:min-content; grid-template-rows:fit-content(45px) 2fr 1fr; height:120px">
					<div class=sc id=b style="writing-mode:vertical-lr">
					<div id=c><i></i><i style="height:36px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 120}},
				"b": {{0, 0, 5, 45}},
				"c": {{0, 0, 5, 45}},
			},
		},
		{
			name: "sizing: percentage rows of a column subgrid",
			src: `<div class=grid id=a><div class=sc id=b style="grid-template-rows:20% 2fr 30px">
					<div id=c></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 30}},
				"b": {{0, 0, 800, 30}},
				"c": {{0, 0, 800, 6}},
			},
		},
		{
			name: "sizing: percentage columns of a row subgrid",
			src: `<div class=grid id=a>
					<div class=sr id=b style="grid-template-columns:20% min-content fit-content(45px)">
					<div id=c></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 0}},
				"b": {{0, 0, 800, 0}},
				"c": {{0, 0, 160, 0}},
			},
		},
		{
			name: "sizing: percentage and flexible columns of a shrunk row subgrid",
			src: `<div class=grid id=a style="justify-items:end">
					<div class=sr id=b style="grid-template-columns:20% 2fr; gap:20px 12px"></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 0}},
				"b": {{785.609375, 0, 14.390625, 0}},
			},
		},
		{
			name: "sizing: percentage rows and a gap",
			src: `<div class=grid id=a>
					<div class=sc id=b style="gap:4px; grid-template-rows:fit-content(45px) 20%">
					<div id=c style="grid-row:2"></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 4}},
				"b": {{0, 0, 800, 4}},
				"c": {{0, 4, 800, 0.796875}},
			},
		},
		{
			name: "sizing: a column subgrid across minmax() rows",
			src: `<div class=grid id=a style="grid-template-rows:minmax(auto,40px) minmax(10px,60px)">
					<div class=sc id=b style="grid-area:1/3/3/4"></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 100}},
				"b": {{533.328125, 0, 266.671875, 100}},
			},
		},
		{
			name: "sizing: an orthogonal subgrid in a fit-content grid",
			src: `<div class=grid id=a style="width:fit-content">
					<div class=sc id=b style="writing-mode:vertical-lr">
					<div id=c style="padding:3px"></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 6, 6}},
				"b": {{0, 0, 6, 6}},
				"c": {{0, 0, 6, 6}},
			},
		},
		{
			name: "sizing: an orthogonal subgrid in a min-content grid",
			src: `<div class=grid id=a style="width:min-content; justify-items:baseline">
					<div class=sc id=b style="writing-mode:vertical-rl; grid-template-rows:30px">
					<div id=c></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 30, 0}},
				"b": {{0, 0, 30, 0}},
				"c": {{0, 0, 30, 0}},
			},
		},
		{
			name: "sizing: a size-contained column subgrid",
			src: `<div class=grid id=a><div class=sc id=b style="contain:size">
					<div id=c style="padding:1px 6px 4px 8px"></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 5}},
				"b": {{0, 0, 800, 5}},
				"c": {{0, 0, 800, 5}},
			},
		},
		{
			name: "sizing: a size-contained row subgrid",
			src: `<div class=grid id=a style="grid-template-columns:auto auto; justify-items:start">
					<div class=sr id=b style="contain:size"><div id=c style="padding:1px 6px 4px 8px"></div></div>
					<div id=d style="width:9px"></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 5}},
				"b": {{0, 0, 14, 0}},
				"c": {{0, 0, 14, 5}},
				"d": {{402.5, 0, 9, 5}},
			},
		},
		{
			name: "layout: an orthogonal item with negative margins",
			src: `<div class=grid id=a style="grid-template-rows:24px"><div class=sr id=b>
					<div class=grid id=c style="writing-mode:vertical-rl; grid-template-columns:30px; margin:-3px 0"></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 24}},
				"b": {{0, 0, 800, 24}},
				"c": {{0, -3, 800, 30}},
			},
		},
		{
			name: "containment: contain-intrinsic-size of a row subgrid",
			src: `<div class=grid id=g style="grid-template-rows:20px 30px">
					<div class=sr id=s style="grid-row:1/3; contain:size; contain-intrinsic-size:20px 70px">
					<div id=a><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 20}},
				"g": {{0, 0, 800, 50}},
				"s": {{0, 0, 800, 70}},
			},
		},
		// The outer row is 10px and 50% of the 70px.
		{
			name: "containment: contain-intrinsic-size of a column subgrid with a percentage row",
			src: `<div class=grid id=g style="grid-template-columns:20px 30px">
					<div class=sc id=s style="align-self:start; grid-column:1/3; contain:size; contain-intrinsic-size:20px 70px; grid-template-rows:10px 50%">
					<div id=a><i></i></div><div id=b></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 20, 10}},
				"b": {{20, 0, 30, 10}},
				"g": {{0, 0, 800, 45}},
				"s": {{0, 0, 50, 70}},
			},
		},
		{
			name: "containment: a zero contain-intrinsic-size",
			src: `<div class=grid id=g style="grid-template-columns:20px 30px">
					<div class=sc id=s style="align-self:start; grid-column:1/3; contain:size; contain-intrinsic-size:0px; grid-template-rows:10px">
					<div id=a><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 20, 10}},
				"g": {{0, 0, 800, 10}},
				"s": {{0, 0, 50, 0}},
			},
		},
		{
			name: "containment: contain-intrinsic-size of an orthogonal subgrid",
			src: `<div class=grid id=g style="grid-template-columns:20px 30px; width:100px">
					<div class=sr id=s style="writing-mode:vertical-rl; padding:3px; grid-column:1/3; contain:size; contain-intrinsic-size:70px 20px">
					<div id=a><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{46, 3, 27, 10}},
				"g": {{0, 0, 100, 16}},
				"s": {{0, 0, 76, 16}},
			},
		},
		{
			name: "containment: contain-intrinsic-size and max-height",
			src: `<div class=grid id=g style="grid-template-columns:20px 30px">
					<div class=sc id=s style="align-self:start; max-height:40px; grid-column:1/3; contain:size; contain-intrinsic-size:20px 70px; grid-template-rows:100%">
					<div id=a><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 20, 40}},
				"g": {{0, 0, 800, 40}},
				"s": {{0, 0, 50, 40}},
			},
		},
		{
			name: "containment: container-type of two keywords stops a subgrid",
			src: `<div class=grid id=g style="grid-template-columns:50px 60px">
					<div class=sc id=s style="grid-column:1/3; container-type:size scroll-state; height:30px">
					<div id=a><i></i></div><div id=b><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 110, 15}},
				"b": {{0, 15, 110, 15}},
				"g": {{0, 0, 800, 30}},
				"s": {{0, 0, 110, 30}},
			},
		},
		{
			name: "containment: container-type in capitals stops a subgrid",
			src: `<div class=grid id=g style="grid-template-columns:50px 60px">
					<div class=sc id=s style="grid-column:1/3; container-type:INLINE-SIZE"><div id=a><i></i></div>
					<div id=b><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 110, 10}},
				"b": {{0, 10, 110, 10}},
				"g": {{0, 0, 800, 20}},
				"s": {{0, 0, 110, 20}},
			},
		},
		{
			name: "layout: an item stretches to an area of no block size",
			src: `<div class=grid id=g style="grid-template-rows:20px"><div class=sr id=s style="padding:15px 0">
					<div id=a><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 15, 800, 0}},
				"g": {{0, 0, 800, 20}},
				"s": {{0, 0, 800, 30}},
			},
		},
		{
			name: "layout: an item stretches to an area of no block size, vertical",
			src: `<div class=grid id=g style="writing-mode:vertical-rl; grid-template-rows:20px">
					<div class=sr id=s style="padding:0 10px"><div id=a><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{10, 0, 0, 10}},
				"g": {{0, 0, 20, 10}},
				"s": {{0, 0, 20, 10}},
			},
		},
		{
			name: "layout: an item stretches to an area of no block size, orthogonal subgrid",
			src: `<div class=grid id=g style="grid-template-columns:20px">
					<div class=sr id=s style="writing-mode:vertical-rl; padding:0 10px">
					<div id=a><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{10, 0, 0, 10}},
				"g": {{0, 0, 800, 10}},
				"s": {{0, 0, 20, 10}},
			},
		},
		{
			name: "layout: an item with margins in an area of no block size",
			src: `<div class=grid id=g style="grid-template-rows:20px"><div class=sr id=s style="padding:10px 0">
					<div id=a style="margin:2px 0; border:1px solid"><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 12, 800, 2}},
				"g": {{0, 0, 800, 20}},
				"s": {{0, 0, 800, 20}},
			},
		},
		{
			name: "layout: an item stretches to a 0px row of a column subgrid",
			src: `<div class=grid id=g style="grid-template-columns:50px">
					<div class=sc id=s style="grid-template-rows:0px 10px"><div id=a><i></i></div>
					<div id=b><i style="width:5px;height:20px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 50, 0}},
				"b": {{0, 0, 50, 10}},
				"g": {{0, 0, 800, 10}},
				"s": {{0, 0, 50, 10}},
			},
		},
		{
			name: "layout: an item stretches to an area of no block size, fragmented",
			src: `<div id=m style="columns:2; height:40px; column-fill:auto">
					<div class=grid id=g style="grid-template-rows:20px 30px">
					<div class=sr id=s style="grid-row:1/3; padding:20px 0 0"><div id=a><i></i></div>
					<div id=b><i></i></div></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 20, 400, 0}},
				"b": {{0, 20, 400, 20}, {400, 0, 400, 10}},
				"g": {{0, 0, 400, 40}, {400, 0, 400, 10}},
				"m": {{0, 0, 800, 40}},
				"s": {{0, 0, 400, 40}, {400, 0, 400, 10}},
			},
		},
		// A percentage inline size that can't be resolved yet is treated as no
		// size, not as auto, when the subgrid's tracks are initialized, and its
		// percentage columns resolve against that. An item that spans only such
		// columns adds nothing to the subgrid's min and max sizes.
		{
			name: "sizing: percentage width and column",
			src: `<div class=grid id=g style="width:min-content">
					<div class=sr id=s style="width:50%; grid-template-columns:25%">
					<div id=a><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 0, 10}},
				"g": {{0, 0, 0, 10}},
				"s": {{0, 0, 0, 10}},
			},
		},
		{
			name: "sizing: percentage width and calc() gap",
			src: `<div class=grid id=g style="width:min-content">
					<div class=sr id=s style="width:50%; column-gap:calc(10% + 4px); grid-template-columns:25% 25%">
					<div id=a><i></i></div><div id=b><i style="width:7px;height:10px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 0, 10}},
				"b": {{4, 0, 0, 10}},
				"g": {{0, 0, 4, 10}},
				"s": {{0, 0, 2, 10}},
			},
		},
		{
			name: "sizing: percentage width, percentage and auto columns",
			src: `<div class=grid id=g style="width:min-content">
					<div class=sr id=s style="width:50%; grid-template-columns:25% auto"><div id=a><i></i></div>
					<div id=b><i style="width:7px;height:10px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 0.875, 10}},
				"b": {{0.875, 0, 7, 10}},
				"g": {{0, 0, 7, 10}},
				"s": {{0, 0, 3.5, 10}},
			},
		},
		{
			name: "sizing: percentage width and auto-fill percentage columns",
			src: `<div class=grid id=g style="width:min-content">
					<div class=sr id=s style="width:50%; grid-template-columns:repeat(auto-fill,25%)">
					<div id=a><i style="width:25px;height:10px"></i></div>
					<div id=b><i style="width:8px;height:10px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 0, 10}},
				"b": {{0, 0, 0, 10}},
				"g": {{0, 0, 0, 10}},
				"s": {{0, 0, 0, 10}},
			},
		},
		{
			name: "sizing: percentage width around a nested subgrid",
			src: `<div class=grid id=g style="width:min-content">
					<div class=sr id=s style="width:50%; grid-template-columns:25% auto">
					<div class=s id=t style="grid-column:1/3; padding:0 4px">
					<div id=a><i style="width:25px;height:10px"></i></div>
					<div id=b><i style="width:8px;height:10px"></i></div></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{4, 0, 0, 10}},
				"b": {{2, 0, 8, 10}},
				"g": {{0, 0, 16, 10}},
				"s": {{0, 0, 8, 10}},
				"t": {{0, 0, 14, 10}},
			},
		},
		{
			name: "sizing: percentage width, margins and padding",
			src: `<div class=grid id=g style="width:min-content">
					<div class=sr id=s style="width:50%; margin:0 6px; padding:0 3px; grid-template-columns:25% auto">
					<div id=a><i style="width:25px;height:10px"></i></div>
					<div id=b><i style="width:8px;height:10px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{9, 0, 3.25, 10}},
				"b": {{12.25, 0, 9.75, 10}},
				"g": {{0, 0, 26, 10}},
				"s": {{6, 0, 19, 10}},
			},
		},
		{
			name: "sizing: percentage height of an orthogonal row subgrid",
			src: `<div class=grid id=g>
					<div class=sr id=s style="writing-mode:vertical-rl; height:50%; grid-template-columns:25% auto">
					<div id=a><i style="width:25px;height:10px"></i></div>
					<div id=b><i style="width:8px;height:10px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 800, 1.25}},
				"b": {{0, 1.25, 800, 10}},
				"g": {{0, 0, 800, 10}},
				"s": {{0, 0, 800, 5}},
			},
		},
		{
			name: "sizing: percentage max-width and column",
			src: `<div class=grid id=g style="width:min-content">
					<div class=sr id=s style="max-width:50%; grid-template-columns:25%">
					<div id=a><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 0.625, 10}},
				"g": {{0, 0, 5, 10}},
				"s": {{0, 0, 2.5, 10}},
			},
		},
		{
			name: "sizing: percentage max-width and fixed column",
			src: `<div class=grid id=g style="width:min-content">
					<div class=sr id=s style="max-width:50%; grid-template-columns:40px">
					<div id=a><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 40, 10}},
				"g": {{0, 0, 40, 10}},
				"s": {{0, 0, 20, 10}},
			},
		},
		{
			name: "sizing: percentage width and max-width",
			src: `<div class=grid id=g style="width:min-content">
					<div class=sr id=s style="width:50%; max-width:50%; grid-template-columns:25% auto">
					<div id=a><i></i></div><div id=b><i style="width:27px;height:10px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 3.375, 10}},
				"b": {{3.375, 0, 27, 10}},
				"g": {{0, 0, 27, 10}},
				"s": {{0, 0, 13.5, 10}},
			},
		},
		{
			name: "containment: contain-intrinsic-size of an orthogonal subgrid that isn't stretched",
			src: `<div class=grid id=g style="grid-template-columns:20px 30px; width:100px">
					<div class=sr id=s style="writing-mode:vertical-rl; padding:3px; align-self:start; grid-column:1/3; contain:size; contain-intrinsic-size:70px 20px">
					<div id=a><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{46, 3, 27, 10}},
				"g": {{0, 0, 100, 16}},
				"s": {{0, 0, 76, 26}},
			},
		},
		{
			name: "baselines: a nested subgrid is measured without the tracks around it",
			src: `<div class=grid id=n4 style="grid-template-columns:20px 60px; align-items:last baseline">
					<div id=n5 style="grid-area:1/2/2/3"><i style="height:20px"></i></div>
					<div class=sc id=n6 style="grid-area:1/1/2/3; grid-template-rows:30px">
					<div id=n7 style="grid-area:1/1/2/2"><i></i><i></i><i></i><i></i><i></i><i></i><i></i><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"n4": {{0, 0, 800, 40}},
				"n5": {{20, 10, 60, 20}},
				"n6": {{0, 10, 80, 30}},
				"n7": {{0, 10, 20, 30}},
			},
		},
		{
			name: "baselines: a nested subgrid is measured without the tracks around it, item over three rows",
			src: `<div class=grid id=n4 style="grid-template-columns:80px 80px; align-items:last baseline">
					<div id=n5 style="grid-area:1/2/2/3"><i style="height:36px"></i></div>
					<div class=sc id=n6 style="grid-area:1/1/2/3; grid-template-rows:60px 71px 71px">
					<div id=n7 style="grid-area:1/2/4/3; margin:-3px 0"><i style="width:43px;height:21px"></i><i style="width:43px;height:21px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"n4": {{0, 0, 800, 220}},
				"n5": {{80, 21, 80, 36}},
				"n6": {{0, 18, 160, 202}},
				"n7": {{80, 15, 80, 208}},
			},
		},
		{
			name: "baselines: a baseline-aligned subgrid around a nested one",
			src: `<div class=grid id=n1 style="grid-template-columns:80px 80px">
					<div id=n2 style="align-self:baseline; grid-area:1/1"><i style="height:40px"></i></div>
					<div class=sc id=n4 style="align-self:baseline; grid-area:1/1/2/3; grid-template-rows:30px max-content; align-items:last baseline">
					<div id=n5 style="grid-area:2/2/3/3"><i style="height:36px"></i></div>
					<div class=sc id=n6 style="grid-area:1/1/3/3; grid-template-rows:60px 71px 71px">
					<div id=n7 style="grid-area:1/2/4/3"><i style="width:43px;height:21px"></i><i style="width:43px;height:21px"></i></div></div></div></div>`,
			want: map[string][]fragRect{
				"n1": {{0, 0, 800, 247}},
				"n2": {{0, 5, 80, 40}},
				"n4": {{0, -21, 160, 247}},
				"n5": {{80, 30, 80, 36}},
				"n6": {{0, 24, 160, 202}},
				"n7": {{80, 24, 80, 202}},
			},
		},
		{
			name: "sizing: an item with a percentage block size before the columns are known",
			src: `<div class=grid id=n2>
					<div class=sc id=n8 style="writing-mode:vertical-lr; align-content:start">
					<div id=n9 style="width:50%"><i></i><i></i></div><div id=n10><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"n10": {{5, 0, 5, 20}},
				"n2":  {{0, 0, 800, 20}},
				"n8":  {{0, 0, 800, 20}},
				"n9":  {{0, 0, 2.5, 20}},
			},
		},
		{
			name: "sizing: an item with a percentage minimum block size before the columns are known",
			src: `<div class=grid id=n2>
					<div class=sc id=n8 style="writing-mode:vertical-lr; align-content:start">
					<div id=n9 style="min-width:50%"><i></i><i></i></div><div id=n10><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"n10": {{5, 0, 5, 20}},
				"n2":  {{0, 0, 800, 20}},
				"n8":  {{0, 0, 800, 20}},
				"n9":  {{0, 0, 5, 20}},
			},
		},
		{
			name: "sizing: an item spanning a percentage row of a subgrid",
			src: `<div id=n1 style="display:grid">
					<div id=n5 style="display:grid; grid-template-columns:subgrid; grid-template-rows:minmax(auto,40px) 20%">
					<div id=n6 style="grid-area:1/1/3/2"><div style="height:90px"></div></div></div></div>`,
			want: map[string][]fragRect{
				"n1": {{0, 0, 800, 90}},
				"n5": {{0, 0, 800, 90}},
				"n6": {{0, 0, 800, 90}},
			},
		},
		{
			name: "sizing: an item spanning a percentage row gap of a subgrid",
			src: `<div id=n1 style="display:grid">
					<div id=n5 style="display:grid; grid-template-columns:subgrid; row-gap:20%; grid-template-rows:minmax(auto,20px) minmax(auto,20px) 10px">
					<div id=n6 style="grid-area:1/1/4/2"><div style="height:90px"></div></div>
					<div id=n7 style="grid-area:2/1"><div style="height:30px"></div></div></div></div>`,
			want: map[string][]fragRect{
				"n1": {{0, 0, 800, 50}},
				"n5": {{0, 0, 800, 50}},
				"n6": {{0, 0, 800, 50}},
				"n7": {{0, 15, 800, 15}},
			},
		},
		{
			name: "sizing: an item spanning a percentage column gap of a subgrid",
			src: `<div id=n1 style="display:grid; grid-template-columns:auto; width:min-content">
					<div id=n5 style="display:grid; grid-template-rows:subgrid; column-gap:20%; grid-template-columns:minmax(auto,20px) minmax(auto,20px)">
					<div id=n6 style="grid-area:1/1/2/3">
					<div style="width:90px;height:5px"></div></div></div></div>`,
			want: map[string][]fragRect{
				"n1": {{0, 0, 40, 5}},
				"n5": {{0, 0, 40, 5}},
				"n6": {{0, 0, 40, 5}},
			},
		},
		{
			name: "containment: size containment ignores the inherited rows",
			src: `<div id=n1 style="display:grid; grid-template-rows:20px 20px">
					<div id=n2 style="grid-area:1/2/3/3; display:grid; grid-template-rows:subgrid [a] [b] [c]; gap:10px 6px; contain:size"></div></div>`,
			want: map[string][]fragRect{
				"n1": {{0, 0, 800, 40}},
				"n2": {{400, 0, 400, 0}},
			},
		},
		{
			name: "containment: size containment ignores the template areas of a row subgrid",
			src: `<div id=n1 style="display:grid; grid-template-rows:20px 20px">
					<div id=n2 style="grid-area:1/2/4/3; display:grid; grid-template-rows:subgrid; grid-template-areas:'a' 'b'; gap:10px 6px; contain:size"></div></div>`,
			want: map[string][]fragRect{
				"n1": {{0, 0, 800, 40}},
				"n2": {{400, 0, 400, 0}},
			},
		},
		{
			// #t is measured twice while the rows of #g are sized: in the whole
			// width of #s, which is laid out as a grid of its own there, and in
			// #s's first column.
			name: "baselines: a subgrid measured in two spaces",
			src: `<div class=grid id=g style="width:110px;grid-template-columns:20px 80px 10px;align-items:baseline">
					<div id=y style="grid-area:1/3"><i></i></div>
					<div class=sc id=s style="grid-area:1/1/2/3;grid-template-rows:60px;align-items:baseline">
					<div class=sc id=t style="grid-column:1/2;grid-template-rows:50px;align-items:baseline">
					<div id=p style="padding-top:50%"><i></i></div></div>
					<div id=x style="grid-area:1/2"><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 110, 60}},
				"y": {{100, 10, 10, 10}},
				"s": {{0, 0, 100, 60}},
				"t": {{0, 0, 20, 50}},
				"p": {{0, 0, 20, 20}},
				"x": {{20, 10, 80, 10}},
			},
		},
		{
			// The rows that s takes have a fixed size, so the space that the
			// grid distributes once its auto row is sized does not reach s.
			name: "sizing: a subgrid of the fixed rows of a grid with an auto one",
			src: `<div class=grid id=g style="width:100px; height:200px; align-content:space-between; grid-template-rows:auto 20px 20px">
					<div class=s id=s style="grid-row:2/4"><div id=a></div><div id=b></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 80, 100, 20}},
				"b": {{0, 100, 100, 20}},
				"g": {{0, 0, 100, 200}},
				"s": {{0, 80, 100, 40}},
			},
		},
		{
			name: "sizing: a subgrid of the fixed columns of a grid with an auto one",
			src: `<div class=grid id=g style="width:200px; justify-content:space-between; grid-template-columns:auto 20px 20px">
					<div class=sc id=s style="grid-column:2/4"><div id=a><i></i></div><div id=b><i></i></div></div>
					<div id=c style="grid-area:1/1"><i></i></div></div>`,
			want: map[string][]fragRect{
				"a": {{82.5, 0, 20, 10}},
				"b": {{102.5, 0, 20, 10}},
				"c": {{0, 0, 5, 10}},
				"g": {{0, 0, 200, 10}},
				"s": {{82.5, 0, 117.5, 10}},
			},
		},
		{
			name: "sizing: a nested subgrid of the fixed columns of a grid with an auto one",
			src: `<div class=grid id=g style="width:200px; justify-content:space-between; grid-template-columns:auto 20px 20px">
					<div class=sc id=s style="grid-column:1/4"><div id=c><i></i></div>
						<div class=sc id=t style="grid-column:2/4"><div id=a><i></i></div><div id=b><i></i></div></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{82.5, 0, 20, 10}},
				"b": {{102.5, 0, 20, 10}},
				"c": {{0, 0, 5, 10}},
				"g": {{0, 0, 200, 10}},
				"s": {{0, 0, 200, 10}},
				"t": {{82.5, 0, 117.5, 10}},
			},
		},
		{
			// The columns of g have no size yet when y contributes its block size to
			// them, so y is laid out at its max-content size, which counts the shim of
			// the baseline synthesized for that size, while the baseline of the track
			// is measured at y's min-content size.
			name: "baseline: an orthogonal subgrid's item in columns without a size",
			src: `<div class=grid id=g style="width:min-content">
					<div class=sc id=s style="writing-mode:vertical-lr"><div id=y style="align-self:baseline"><i style="width:15px; height:5px"></i><i style="width:30px; height:25px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 45, 30}},
				"s": {{0, 0, 45, 30}},
				"y": {{0, 0, 30, 30}},
			},
		},
		{
			name: "baseline: a last baseline in columns without a size",
			src: `<div class=grid id=g style="width:min-content">
					<div class=sc id=s style="writing-mode:vertical-lr"><div id=y style="align-self:last baseline"><i style="width:40px; height:5px"></i><i style="width:16px; height:25px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 56, 30}},
				"s": {{0, 0, 56, 30}},
				"y": {{16, 0, 40, 30}},
			},
		},
		{
			// The size of s, a percentage of a row without a size, is 0 when the tree is
			// built, and so is its column. Nothing measures s in a flexible row of a
			// grid with a definite height, so the column keeps that size.
			name: "sizing: a percentage column of an orthogonal subgrid in a flexible row",
			src: `<div class=grid id=g style="width:100px; height:150px; grid-template-rows:10% minmax(0,1fr)">
					<div class=sr id=s style="grid-row:2; writing-mode:vertical-lr; height:50%; grid-template-columns:25%"><div id=y><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 100, 150}},
				"s": {{0, 15, 100, 67.5}},
				"y": {{0, 15, 100, 0}},
			},
		},
		{
			name: "sizing: a percentage column of a subgrid in a flexible column",
			src: `<div class=grid id=g style="width:100px; height:150px; grid-template-columns:10% minmax(0,1fr)">
					<div class=sr id=s style="grid-column:2; width:50%; grid-template-columns:25%"><div id=y><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 100, 150}},
				"s": {{10, 0, 45, 150}},
				"y": {{10, 0, 0, 150}},
			},
		},
		{
			name: "sizing: percentage rows of a subgrid with an aspect ratio",
			src: `<div class=grid id=g style="width:400px; grid-template-columns:auto">
					<div class=sc id=s style="grid-template-rows:50% 50%; aspect-ratio:1">
					<div id=a></div><div id=b></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 400, 200}},
				"b": {{0, 200, 400, 200}},
				"g": {{0, 0, 400, 400}},
				"s": {{0, 0, 400, 400}},
			},
		},
		{
			name: "sizing: percentage rows of a subgrid with a width and an aspect ratio",
			src: `<div class=grid id=g style="width:400px; grid-template-columns:auto">
					<div class=sc id=s style="grid-template-rows:25% 75%; width:120px; aspect-ratio:2; align-self:start">
					<div id=a></div><div id=b></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 400, 50}},
				"b": {{0, 50, 400, 150}},
				"g": {{0, 0, 400, 200}},
				"s": {{0, 0, 400, 200}},
			},
		},
		{
			name: "sizing: percentage rows of a subgrid with an aspect ratio in a fixed column",
			src: `<div class=grid id=g style="width:400px; grid-template-columns:120px">
					<div class=sc id=s style="grid-template-rows:25% 75%; aspect-ratio:2; align-self:start">
					<div id=a></div><div id=b></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 120, 15}},
				"b": {{0, 15, 120, 45}},
				"g": {{0, 0, 400, 60}},
				"s": {{0, 0, 120, 60}},
			},
		},
		{
			name: "sizing: rows of a subgrid with a width and an aspect ratio, aligned to the end",
			src: `<div class=grid id=g style="width:400px; grid-template-columns:auto">
					<div class=sc id=s style="grid-template-rows:10px 25%; align-content:end; width:120px; aspect-ratio:2; align-self:start">
					<div id=a></div><div id=b></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 140, 400, 10}},
				"b": {{0, 150, 400, 50}},
				"g": {{0, 0, 400, 200}},
				"s": {{0, 0, 400, 200}},
			},
		},
		// While it is measured, a size-contained subgrid takes the size of its own
		// rows for the available one: nothing, for percentages.
		{
			name: "sizing: percentage rows of a size-contained subgrid with an aspect ratio",
			src: `<div class=grid id=g style="width:400px; grid-template-columns:auto">
					<div class=sc id=s style="align-self:start; grid-template-rows:25% 75%; width:120px; aspect-ratio:2; contain:size">
					<div id=a></div><div id=b></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 400, 15}},
				"b": {{0, 15, 400, 45}},
				"g": {{0, 0, 400, 200}},
				"s": {{0, 0, 400, 200}},
			},
		},
		{
			name: "sizing: end-aligned rows of a size-contained subgrid with an aspect ratio",
			src: `<div class=grid id=g style="width:400px; grid-template-columns:auto">
					<div class=sc id=s style="align-self:start; grid-template-rows:10px 25%; width:120px; aspect-ratio:2; contain:size; align-content:end">
					<div id=a></div><div id=b></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 35, 400, 10}},
				"b": {{0, 45, 400, 15}},
				"g": {{0, 0, 400, 200}},
				"s": {{0, 0, 400, 200}},
			},
		},
		{
			name: "sizing: a percentage row gap of a size-contained subgrid with an aspect ratio",
			src: `<div class=grid id=g style="width:400px; grid-template-columns:auto">
					<div class=sc id=s style="align-self:start; grid-template-rows:10px 20px; row-gap:10%; width:120px; aspect-ratio:2; contain:size">
					<div id=a></div><div id=b></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 400, 13}},
				"b": {{0, 16, 400, 23}},
				"g": {{0, 0, 400, 200}},
				"s": {{0, 0, 400, 200}},
			},
		},
		// The rows of a subgrid that are all of a fixed size keep their offsets,
		// but lose the gap or the space between them, once Chrome 159 has measured
		// the subgrid for its parent: an item ends where the next one starts.
		{
			name: "sizing: a percentage row gap of a subgrid with a width and an aspect ratio",
			src: `<div class=grid id=g style="width:400px; grid-template-columns:auto">
					<div class=sc id=s style="grid-template-rows:10px 20px; row-gap:10%; width:120px; aspect-ratio:2; align-self:start">
					<div id=a></div><div id=b></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 400, 16}},
				"b": {{0, 16, 400, 26}},
				"g": {{0, 0, 400, 200}},
				"s": {{0, 0, 400, 200}},
			},
		},
		{
			name: "sizing: distributed space between the rows of a subgrid with a height",
			src: `<div class=grid id=g style="width:400px; grid-template-columns:auto">
					<div class=sc id=s style="grid-template-rows:10px 20px; align-content:space-evenly; height:60px; align-self:start">
					<div id=a></div><div id=b></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 10, 400, 20}},
				"b": {{0, 30, 400, 30}},
				"g": {{0, 0, 400, 60}},
				"s": {{0, 0, 400, 60}},
			},
		},
		{
			name: "sizing: a percentage row gap of a subgrid with one row",
			src: `<div class=grid id=g style="width:400px; grid-template-columns:auto">
					<div class=sc id=s style="align-self:start; grid-template-rows:10px; row-gap:10%; width:120px; aspect-ratio:2">
					<div id=a></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 400, 16}},
				"g": {{0, 0, 400, 200}},
				"s": {{0, 0, 400, 200}},
			},
		},
		{
			name: "sizing: distributed space of a subgrid with one row and a height",
			src: `<div class=grid id=g style="width:400px; grid-template-columns:auto">
					<div class=sc id=s style="align-self:start; grid-template-rows:10px; align-content:space-evenly; height:60px">
					<div id=a></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 25, 400, 35}},
				"g": {{0, 0, 400, 60}},
				"s": {{0, 0, 400, 60}},
			},
		},
		// The gap is a percentage of the subgrid's width, which is not known while
		// a min-content grid is measured. Chrome 159 keeps that size of the
		// subgrid and does not lay its column out again with the gap of 4px.
		{
			name: "sizing: a percentage gap of a subgrid in a grid with a width",
			src: `<div class=grid id=g style="width:400px; grid-template-columns:minmax(auto,40px)">
					<div class=sr id=s style="grid-template-columns:30px; column-gap:10%">
					<div id=a></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 34, 0}},
				"g": {{0, 0, 400, 0}},
				"s": {{0, 0, 40, 0}},
			},
		},
		{
			name: "sizing: a percentage gap of a subgrid that a min-content grid has measured",
			src: `<div class=grid id=g style="width:min-content; grid-template-columns:minmax(auto,40px)">
					<div class=sr id=s style="grid-template-columns:30px; column-gap:10%">
					<div id=a></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 30, 0}},
				"g": {{0, 0, 30, 0}},
				"s": {{0, 0, 30, 0}},
			},
		},
		{
			name: "sizing: the scrollbar of a subgrid",
			src: `<div class=grid id=g style="width:400px; grid-template-columns:auto auto">
					<div class=sc id=s style="overflow-y:scroll">
					<div id=x style="width:30px; height:40px"></div></div><div id=y style="width:10px"></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 400, 40}},
				"s": {{0, 0, 217.5, 40}},
				"x": {{0, 0, 30, 40}},
				"y": {{217.5, 0, 10, 40}},
			},
		},
		{
			name: "sizing: an auto scrollbar of a subgrid in a min-content grid",
			src: `<div class=grid id=g style="width:min-content; grid-template-columns:auto auto">
					<div class=sc id=s style="overflow-y:auto; height:20px">
					<div id=x style="width:30px; height:40px"></div></div><div id=y style="width:10px"></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 55, 20}},
				"s": {{0, 0, 45, 20}},
				"x": {{0, 0, 30, 40}},
				"y": {{45, 0, 10, 20}},
			},
		},
		{
			name: "fallback size: percentage padding resolves against nothing",
			src: `<div class=grid id=g style="grid-template-columns:auto; justify-content:start">
					<div class=sc id=s style="writing-mode:vertical-lr">
					<div id=x style="padding-left:50%"><i style="display:inline-block;width:24px;height:10px"></i><i style="display:inline-block;width:24px;height:10px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 800, 20}},
				"s": {{0, 0, 24, 20}},
				"x": {{0, 0, 24, 20}},
			},
		},
		{
			name: "fallback size: percentage margins resolve against nothing",
			src: `<div class=grid id=g style="grid-template-columns:auto; justify-content:start">
					<div class=sc id=s style="writing-mode:vertical-lr">
					<div id=x style="margin-left:50%"><i style="display:inline-block;width:24px;height:10px"></i><i style="display:inline-block;width:24px;height:10px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 800, 20}},
				"s": {{0, 0, 24, 20}},
				"x": {{10, 0, 14, 20}},
			},
		},
		{
			name: "unmeasured: a scroll container keeps its gutter",
			src: `<div class=grid id=g style="width:400px; grid-template-columns:minmax(auto,40px)">
					<div class=sr id=s style="grid-template-columns:30px; column-gap:10%; overflow:hidden">
					<div id=x style="height:10px"></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 400, 10}},
				"s": {{0, 0, 40, 10}},
				"x": {{0, 0, 30, 10}},
			},
		},
		{
			name: "unmeasured: a min-width keeps the gutter",
			src: `<div class=grid id=g style="width:400px; grid-template-columns:minmax(auto,40px)">
					<div class=sr id=s style="grid-template-columns:30px; column-gap:10%; min-width:50px">
					<div id=x style="height:10px"></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 400, 10}},
				"s": {{0, 0, 50, 10}},
				"x": {{0, 0, 30, 10}},
			},
		},
		{
			name: "unmeasured: a subgrid with two columns of its own",
			src: `<div class=grid id=g style="width:400px; grid-template-columns:minmax(auto,40px)">
					<div class=sr id=s style="grid-template-columns:10px 10px; column-gap:10%; overflow:hidden">
					<div id=x style="height:10px"></div><div id=y style="height:10px"></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 400, 10}},
				"s": {{0, 0, 40, 10}},
				"x": {{0, 0, 10, 10}},
				"y": {{14, 0, 10, 10}},
			},
		},
		{
			name: "unmeasured: a min-width of min-content reads the size",
			src: `<div class=grid id=g style="width:400px; height:300px; grid-template-columns:minmax(auto,40px)">
					<div class=sr id=s style="writing-mode:horizontal-tb; grid-template-columns:10px 10px; column-gap:10%; min-width:min-content">
					<div id=x style="min-width:5px; min-height:10px"></div>
					<div id=y style="min-width:5px; min-height:10px"></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 400, 300}},
				"s": {{0, 0, 40, 300}},
				"x": {{0, 0, 10, 300}},
				"y": {{10, 0, 10, 300}},
			},
		},
		{
			name: "unmeasured: a vertical subgrid in columns",
			src: `<div class=grid id=g style="width:400px; height:300px; grid-template-columns:minmax(auto,40px)">
					<div class=sc id=s style="writing-mode:vertical-lr; grid-template-rows:30px; row-gap:10%; overflow:hidden">
					<div id=x style="min-width:5px; min-height:10px"></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 400, 300}},
				"s": {{0, 0, 40, 300}},
				"x": {{0, 0, 30, 300}},
			},
		},
		{
			name: "unmeasured: a min-width of min-content is no size on the block axis",
			src: `<div class=grid id=g style="width:400px; height:300px; grid-template-columns:minmax(auto,40px)">
					<div class=sc id=s style="writing-mode:vertical-lr; grid-template-rows:30px; row-gap:10%; min-width:min-content">
					<div id=x style="min-width:5px; min-height:10px"></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 400, 300}},
				"s": {{0, 0, 40, 300}},
				"x": {{0, 0, 30, 300}},
			},
		},
		{
			name: "unmeasured: a horizontal subgrid in rows",
			src: `<div class=grid id=g style="width:400px; height:300px; grid-template-rows:minmax(auto,40px)">
					<div class=sc id=s style="writing-mode:horizontal-tb; grid-template-rows:30px; row-gap:10%; overflow:hidden">
					<div id=x style="min-width:5px; min-height:10px"></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 400, 300}},
				"s": {{0, 0, 400, 40}},
				"x": {{0, 0, 400, 30}},
			},
		},
		{
			name: "unmeasured: a min-height of min-content is no size on the block axis",
			src: `<div class=grid id=g style="width:400px; height:300px; grid-template-rows:minmax(auto,40px)">
					<div class=sc id=s style="writing-mode:horizontal-tb; grid-template-rows:30px; row-gap:10%; min-height:min-content">
					<div id=x style="min-width:5px; min-height:10px"></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 400, 300}},
				"s": {{0, 0, 400, 40}},
				"x": {{0, 0, 400, 30}},
			},
		},
		{
			name: "unmeasured: a vertical subgrid in rows",
			src: `<div class=grid id=g style="width:400px; height:300px; grid-template-rows:minmax(auto,40px)">
					<div class=sr id=s style="writing-mode:vertical-lr; grid-template-columns:30px; column-gap:10%; overflow:hidden">
					<div id=x style="min-width:5px; min-height:10px"></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 400, 300}},
				"s": {{0, 0, 400, 40}},
				"x": {{0, 0, 400, 30}},
			},
		},
		{
			name: "scrollbar: a subgrid that gets one is measured again",
			src: `<div style="width:400px;height:50px;overflow-y:auto">
					<div class=grid id=g style="grid-template-columns:minmax(min-content,80px); grid-template-rows:20px">
					<div class=sr id=s style="grid-template-columns:30px; overflow-y:auto; column-gap:10%">
					<div id=x style="height:40px"></div></div></div><div style="height:60px"></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 385, 20}},
				"s": {{0, 0, 80, 20}},
				"x": {{0, 0, 36.5, 40}},
			},
		},
		{
			name: "scrollbar: a scroll container without one keeps its measure",
			src: `<div style="width:400px;height:50px;overflow-y:auto">
					<div class=grid id=g style="grid-template-columns:minmax(min-content,80px); grid-template-rows:20px">
					<div class=sr id=s style="grid-template-columns:30px; overflow-y:auto; column-gap:10%">
					<div id=x style="height:10px"></div></div></div><div style="height:60px"></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 385, 20}},
				"s": {{0, 0, 80, 20}},
				"x": {{0, 0, 30, 10}},
			},
		},
		{
			name: "scrollbar: a subgrid that gets one, in a definite column",
			src: `<div style="width:400px;height:50px;overflow-y:auto">
					<div class=grid id=g style="grid-template-columns:minmax(min-content,40px); grid-template-rows:20px">
					<div class=sr id=s style="grid-template-columns:30px; overflow-y:auto; column-gap:10%; overflow-x:hidden">
					<div id=x style="height:40px"></div></div></div><div style="height:60px"></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 385, 20}},
				"s": {{0, 0, 45, 20}},
				"x": {{0, 0, 32.5, 40}},
			},
		},
		{
			name: "baselines: last, a full height item fills its own row",
			src: `<div class=grid id=g style="width:200px; height:52px; grid-template-columns:22px">
					<div class=sc id=s style="align-items:last baseline; align-content:start">
					<div id=a style="height:100%"><i style="height:27px"></i></div>
					<div id=b><i style="height:25px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 22, 27}},
				"b": {{0, 27, 22, 25}},
				"g": {{0, 0, 200, 52}},
				"s": {{0, 0, 22, 52}},
			},
		},
		{
			name: "baselines: last, a full height item above a taller one",
			src: `<div class=grid id=g style="width:200px; height:52px; grid-template-columns:22px">
					<div class=sc id=s style="align-items:last baseline; align-content:start">
					<div id=a style="height:100%"><i style="height:27px"></i></div>
					<div id=b><i style="height:40px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 22, 27}},
				"b": {{0, 27, 22, 40}},
				"g": {{0, 0, 200, 52}},
				"s": {{0, 0, 22, 67}},
			},
		},
		{
			name: "baselines: last, a half height item at the end of its own row",
			src: `<div class=grid id=g style="width:200px; height:52px; grid-template-columns:22px">
					<div class=sc id=s style="align-items:last baseline; align-content:start">
					<div id=a style="height:50%"><i style="height:27px"></i></div>
					<div id=b><i style="height:25px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 13.5, 22, 13.5}},
				"b": {{0, 27, 22, 25}},
				"g": {{0, 0, 200, 52}},
				"s": {{0, 0, 22, 52}},
			},
		},
		{
			name: "sizing: a percentage inline size in an orthogonal subgrid of an auto column",
			src: `<div class=grid id=g style="grid-template-columns:auto; justify-content:start">
					<div class=sc id=s style="writing-mode:vertical-lr">
					<div id=a style="height:50%"><i style="width:24px"></i><i style="width:24px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 800, 20}},
				"s": {{0, 0, 24, 20}},
				"a": {{0, 0, 24, 10}},
			},
		},
		{
			name: "sizing: a percentage inline size with margins in an orthogonal subgrid of an auto column",
			src: `<div class=grid id=g style="grid-template-columns:auto; justify-content:start">
					<div class=sc id=s style="writing-mode:vertical-lr">
					<div id=a style="margin:3px 0 5px; height:50%"><i style="width:24px"></i><i style="width:24px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 800, 28}},
				"s": {{0, 0, 24, 28}},
				"a": {{0, 3, 24, 14}},
			},
		},
		{
			name: "sizing: percentages in both axes in an orthogonal subgrid of an auto column",
			src: `<div class=grid id=g style="grid-template-columns:auto; justify-content:start">
					<div class=sc id=s style="writing-mode:vertical-lr">
					<div id=a style="height:50%; width:50%"><i style="width:24px"></i><i style="width:24px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 800, 20}},
				"s": {{0, 0, 24, 20}},
				"a": {{0, 0, 12, 10}},
			},
		},
		{
			// A subgrid is as wide as its columns even when its padding is wider. Its
			// children are placed from its right edge, 8px of padding inside it.
			name: "padding: a right-to-left subgrid narrower than its padding",
			src: `<div class=grid id=g style="width:200px; grid-template-columns:10px">
					<div class=sc id=s style="direction:rtl; padding:0 8px"><div id=y><i></i></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 200, 10}},
				"s": {{0, 0, 10, 10}},
				"y": {{2, 0, 0, 10}},
			},
		},
		{
			name: "padding: a positioned child of a right-to-left subgrid narrower than its padding",
			src: `<div class=grid id=g style="width:200px; grid-template-columns:10px">
					<div class=sc id=s style="position:relative; direction:rtl; padding:0 8px"><div id=y style="position:absolute; width:4px; height:4px"></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 200, 0}},
				"s": {{0, 0, 10, 0}},
				"y": {{6, 0, 4, 4}},
			},
		},
		{
			// The same from the bottom edge. The block size of a subgrid always holds its
			// padding, so in both directions it is the inline axis that is too short.
			name: "padding: a vertical right-to-left subgrid shorter than its padding",
			src: `<div class=grid id=g style="width:200px; grid-template-columns:10px; grid-template-rows:10px">
					<div class=sc id=s style="writing-mode:vertical-lr; direction:rtl; padding:8px 0"><div id=y style="width:4px; height:4px"></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 200, 10}},
				"s": {{0, 0, 10, 10}},
				"y": {{0, -2, 4, 4}},
			},
		},
		{
			name: "padding: a sideways-lr subgrid shorter than its padding",
			src: `<div class=grid id=g style="width:200px; grid-template-columns:10px; grid-template-rows:10px">
					<div class=sc id=s style="writing-mode:sideways-lr; padding:8px 0"><div id=y style="width:4px; height:4px"></div></div></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 200, 10}},
				"s": {{0, 0, 10, 10}},
				"y": {{0, -2, 4, 4}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expectFragmentsFrom(t, subgridStyle+tt.src, tt.want, "Chrome 159")
		})
	}
}

// An item of a subgrid that asks for baseline alignment, but whose track has no
// shared baseline since its percentage size made it fall back, is at its
// fallback alignment, as in an ordinary grid. This differs from Chrome 159 on
// purpose: it places such an item of a subgrid from an unset baseline
// (LayoutUnit::Min()), 2^25 pixels off the page. The wanted rects are Chrome
// 159's for the same page with an ordinary grid in the subgrid's place.
func TestSubgridItemWithoutSharedBaseline(t *testing.T) {
	for _, tt := range []struct {
		alignment string
		y         float64
	}{
		{"baseline", 3},
		{"last baseline", 13},
	} {
		for _, class := range []string{"grid", "sc", "sr"} {
			t.Run(tt.alignment+" "+class, func(t *testing.T) {
				src := fmt.Sprintf(`<div class=grid style="writing-mode:vertical-rl">
						<div class=%s style="justify-items:%s">
						<div id=a style="grid-area:1/1; margin:3px 0 5px; border:1px solid; height:50%%"></div>
						<div id=b style="grid-area:1/1; height:40px; justify-self:start"></div></div></div>`, class, tt.alignment)
				expectFragmentsFrom(t, subgridStyle+src, map[string][]fragRect{
					"a": {{0, tt.y, 2, 22}},
					"b": {{0, 0, 2, 40}},
				}, "Chrome 159, in an ordinary grid")
			})
		}
	}
}

// A nested subgrid is measured for the baselines of each grid around it, but
// the layouts do not double at every level, also where an ordinary grid lies
// between each two subgrids: 16 levels take at most 8 times those of 8 (cubic
// in the depth), not 256 or 16 times. Blink has the measure cache of the box
// for this.
func TestSubgrid_NestedBaselineSubgridsDoNotDouble(t *testing.T) {
	const (
		baseline = "display:grid;align-self:baseline;align-items:baseline;"
		columns  = baseline + "grid-template-columns:subgrid;"
		ordinary = baseline + "grid-column:1/3;"
	)
	for _, tt := range []struct {
		name   string
		styles []string // of the levels, in turn
	}{
		{"rows of its own", []string{columns + "grid-column:1/3;grid-template-rows:20px 20px"}},
		{"auto rows", []string{columns + "grid-column:1/3"}},
		{"one column", []string{columns + "grid-column:1/2;grid-template-rows:20px"}},
		{"orthogonal", []string{columns + "grid-column:1/3;writing-mode:vertical-lr"}},
		{"both axes", []string{columns + "grid-column:1/3;grid-template-rows:subgrid"}},
		{"in turn with ordinary grids", []string{columns + "grid-column:1/3;grid-template-rows:20px 20px", ordinary}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			open := func(level int) string { return `<div style="` + tt.styles[level%len(tt.styles)] + `">` }
			const container = "display:grid;grid-template-columns:50px 50px;align-items:baseline"
			r8, r16 := nestedLayoutRuns(t, container, open, 8), nestedLayoutRuns(t, container, open, 16)
			if r16 > 8*r8 {
				t.Errorf("layout runs at depths 8, 16 = %d, %d; want at most 8 times as many", r8, r16)
			}
		})
	}
}

// A grid with a subgrid measures its items once for its min-content and
// max-content sizes, so that grids nested in subgrids are not measured twice as
// often at every other level: 24 levels take at most 4 times the allocations of
// 12, not 64 times. The layouts, which stay linear, would not show it.
func TestSubgrid_NestedMinMaxSizesDoNotDouble(t *testing.T) {
	allocs := func(depth int) float64 {
		src := `<div class=grid style="width:100px">` +
			strings.Repeat(`<div class=sc style="align-self:start"><div class=grid style="align-self:start">`, depth/2) +
			`<i></i>` + strings.Repeat(`</div></div>`, depth/2) + `</div>`
		return testing.AllocsPerRun(1, func() { layoutRootTestHTML(t, gridPage(subgridStyle+src)) })
	}
	if a12, a24 := allocs(12), allocs(24); a24 > 4*a12 {
		t.Errorf("allocations at depths 12, 24 = %v, %v; want at most 4 times as many", a12, a24)
	}
}
