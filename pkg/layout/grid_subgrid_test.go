package layout

import "testing"

// Subgrids (LOU-692): geometry. The expected rects are getClientRects() of each element
// in Chrome 159 (feb46ee808abee961e9321277b70b55697d3f8ad), measured on these
// same pages.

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
						<div id=a style="grid-column:z"><i></i></div>
						<div id=b style="grid-column:x"><i></i></div>
						<div id=c style="grid-column:z/w"><i></i></div></div></div>`,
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
						<div id=a style="grid-column:d"><i></i></div>
						<div id=b style="grid-column:1"><i></i></div></div></div>`,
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
			src: `<div class=grid style="width:200px; align-items:baseline; grid-template-columns:repeat(3,auto)">
					<div id=a style="padding-top:20px"><i style="width:10px;height:10px"></i></div>
					<div class=grid id=g style="grid-column:2/4; grid-template:subgrid/auto auto; align-items:baseline">
						<div id=b><i style="width:10px;height:12px"></i></div>
						<div id=c style="padding-bottom:9px"><i style="width:10px;height:40px"></i></div></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 10, 66.65625, 30}},
				"b": {{66.65625, 28, 66.671875, 12}},
				"c": {{133.328125, 0, 66.671875, 49}},
				"g": {{66.65625, 0, 133.34375, 49}},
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expectFragmentsFrom(t, subgridStyle+tt.src, tt.want, "Chrome 159")
		})
	}
}
