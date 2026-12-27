"""Lane schedule for PLAN.md. Edit sizes, dependencies or files, then run: python3 schedule.py
It asserts that no two items running at the same time list the same file."""
import heapq,collections,itertools,json,sys
L='pkg/layout/';C='pkg/css/';R='pkg/render/';T='pkg/text/';J='pkg/js/';H='pkg/html/'
LB=[L+'line_breaker.go'];IL=[L+'inline_layout.go'];II=[L+'inline_item.go'];RN=[R+'render.go'];ST=[C+'style.go'];CA=[C+'cascade.go'];TB=[L+'layout_tree_builder.go']
HS=[T+'harfbuzz_shaper.go'];SR=[T+'shape_result.go'];BI=[T+'text_break_iterator.go']
I=[] # id,title,tests,model,size,deps,files
def a(id,t,n,m,s,d,f): I.append(dict(id=id,title=t,n=n,m=m,s=s,d=d.split(),f=sorted(set(f))))
# T inline layout
a('T1','Finish #717: only space/LF/tab/CR collapse',34,'O',2,'',LB+IL+II+TB+RN+HS+BI+[L+'flex_layout.go',L+'grid_layout.go',L+'ruby_inline_items.go',L+'svg/svg_text.go',T+'character.go',T+'harfbuzz_face.go',T+'measure.go'])
a('T2','LineInfo: alignment width, hang width, bidi trailing spaces, break-spaces',64,'O',3,'T1 C1',LB+IL+[L+'bidi.go',L+'line_info.go+'])
a('T3','LineBreaker re-port: states, trailing spaces, overflow/rewind; split inline_layout.go',14,'O',6,'T2 T5 X1',LB+IL+II+[L+'line_breaker_ruby.go',L+'min_max_sizing.go',L+'bidi.go',L+'inline_item_result.go+',L+'justification_utils.go+',L+'paragraph_line_breaker.go+',L+'logical_line_builder.go+'])
a('T4','line-break: loose rules',5,'S',1,'T1',BI)
a('T5','Segment break beside U+200B',2,'S',1,'T1',II)
a('T6','Tabs as control items',24,'O',3,'T3 S3 C2',LB+II+RN+SR+[T+'font.go'])
a('T7','HyphenString and per-item hyphen',12,'O',3,'T3 S5 C2',LB+[L+'inline_layout_ruby.go',L+'hyphen_result.go+'])
a('T8','Justification',17,'O',3,'T3 S4 C2',[L+'justification_utils.go+',T+'justification_opportunity.go+',SR[0]])
a('T9','text-indent: hanging, each-line, OOF static position',8,'O',3,'T3 C2',LB+IL+[L+'min_max_sizing.go'])
a('T10','text-wrap: balance (ParagraphLineBreaker, ScoreLineBreaker)',9,'O',3,'T3 T9',[L+'paragraph_line_breaker.go+',L+'score_line_breaker.go+'])
a('T11','word-break: auto-phrase',9,'O',3,'T3 T4',BI+[T+'phrase data+'])
a('T12','hyphens: auto with Chromium\'s patterns',10,'O',3,'T7',LB+[T+'hyphenation.go+'])
a('T13','Thai/Khmer/Burmese dictionaries; fonts for 5 scripts',7,'O',3,'T11',BI+[T+'dictionary_break_engine.go+','fonts/'])
a('T14','Bidi reorder and box rebuild',2,'O',5,'T3',II+[L+'bidi.go',L+'logical_line_builder.go+',L+'inline_box_state.go',L+'inline_node.go+'])
a('T15','Trace the 8 unexplained white-space/bidi tests',8,'O',2,'T14 S5',LB+IL)
a('T16','Re-import line-breaking-text-001 from upstream',1,'S',1,'',['testdata'])
# S shaping
a('S0','mazarin: context, direction, script, ranged features, DrawGlyphs',0,'O',3,'',['mazarin/textshape'])
a('S1','RunSegmenter, ShapeResult/ShapeResultView, HarfBuzzShaper',0,'O',5,'S0 T1',HS+SR+[T+'font.go',T+'run_segmenter.go+',T+'script_run_iterator.go+',T+'shape_result_view.go+'])
a('S2','InlineNode::ShapeText across items',0,'O',5,'S1 T3',LB+IL+II+[L+'inline_node.go+',L+'inline_layout_ruby.go',L+'line_truncator.go',L+'bidi.go',L+'engine.go',L+'font_orientation_segments.go'])
a('S3','Paint the shaped glyphs',35,'O',5,'S2',RN+[R+'paint_layer.go',R+'svg_text_painter.go',R+'text_decoration_skip_ink.go',R+'frame_caret.go',IL[0]])
a('S4','ShapeResultSpacing: letter/word spacing per cluster',9,'S',2,'S3',SR+RN+[T+'shape_result_spacing.go+'])
a('S5','ShapingLineBreaker: reshape at line ends',4,'O',4,'S2',LB+[T+'shaping_line_breaker.go+',SR[0]])
a('S6','text-autospace',23,'O',3,'S4 S5 C2 C14',[L+'text_auto_space.go+',L+'inline_node.go+',SR[0],T+'shaping_line_breaker.go+'])
a('S7','text-spacing-trim (HanKerning)',13,'O',5,'S5 C2',HS+[T+'han_kerning.go+',T+'shaping_line_breaker.go+'])
a('S8','Emoji and variation selectors',4,'O',3,'S1',HS+[T+'font_fallback_iterator.go',T+'symbols_iterator.go+'])
a('S9','Small caps in the shaper',2,'O',3,'S3',HS+RN+[T+'small_caps_iterator.go+'])
a('S10','font-language-override',1,'S',1,'S1 C2 S3',[T+'font_features.go',HS[0]])
a('S11','font-variation-settings and MVAR metrics',2,'O',3,'S0 C2 T1',[T+'font_metrics.go',T+'fontcache.go',T+'measure.go',T+'css_font_selector.go',L+'line_breaker.go',R+'render.go',R+'paint_layer.go'])
a('S12','Trace the 3 unexplained decoration ends',3,'O',2,'S3 S4',RN+[R+'text_decoration_info.go'])
a('X1','text-transform (case mapping, capitalize, math-auto, full-width)',39,'S',3,'T1 C2',II+RN+ST+[C+'text_transform.go+',R+'frame_caret.go'])
a('X2','text-fit',19,'O',5,'T3 C2 S3',IL+RN+[L+'block_layout.go',L+'inline_box_state.go',L+'inline_child_layout_context.go',L+'text_fit_utils.go+',R+'text_decoration_info.go'])
# C css/js/html
a('C1','font shorthand: spaces round the slash',39,'S',1,'',ST)
a('C2','Text properties parsed and computed as Blink does',1,'S',3,'C1',ST+[C+'css_properties.go'])
a('C3','Percentage letter-/word-spacing',4,'S',1,'C2',ST+[C+'animation.go'])
a('C4','text-align: match-parent',2,'S',1,'',CA)
a('C5','Custom properties resolved at the parent; cycles; deferred shorthands',3,'O',4,'C4 C3',ST+CA+[C+'cascade_resolver.go+'])
a('C6','Border width floor; background-size calc()',2,'S',1,'C5',ST+[J+'computed_style.go',R+'background_image_geometry.go'])
a('C7','Generic monospace, from-font, rcap/rex, empty family, Liberation Mono',9,'S',2,'T1 C6',ST+[T+'measure.go',T+'css_font_selector.go',C+'css_primitive_value.go'])
a('C8','{} block as a declaration value',1,'O',2,'',[C+'stylesheet.go'])
a('C9','min()/max()/calc() interpolation',1,'S',2,'C3',[C+'animation.go'])
a('C10','<base href>; stylesheets in child frames; URL space',2,'S',2,'C5',CA+[H+'parser.go',C+'css_style_sheet.go',L+'engine.go','pkg/visualtest'])
a('C11','of-type with prefixes; checkedness; iframe size attributes',3,'S',2,'C5',CA+[C+'matcher.go',J+'dom.go',H+'dom.go'])
a('C12','Truncate lengths to LayoutUnit; 15px scrollbars',2,'S',2,'C4',CA+[L+'fragment_geometry.go'])
a('C13','Range.selectNode; createLinearGradient',3,'S',1,'',[J+'dom_selection.go',J+'canvas_rendering_context_2d.go'])
a('C14','CharacterData.replaceData/deleteData',0,'S',1,'',[J+'dom.go'])
a('C15','Scroll into view, including focus()',2,'O',3,'C11',[J+'dom.go',J+'scroll_into_view.go+'])
a('C16','display: table-column on any element',1,'O',3,'C7 T14',ST+CA+TB+II+[L+'table_layout.go',C+'contain.go'])
a('C17','<picture> source selection',1,'S',2,'',[J+'html_image_element.go',H+'html_srcset_parser.go+'])
a('C18','Cross-origin image orientation; URL class; image documents',7,'O',3,'C10 C13 C17',['pkg/images/loader.go',L+'intrinsic_sizing.go',J+'dom.go',J+'canvas_rendering_context_2d.go',L+'engine.go','pkg/visualtest'])
a('C19','Form controls: inner editor, button text, range; textarea scrollbar',8,'O',5,'C18 C15 T3',CA+TB+[H+'text_control_element.go',J+'dom.go',L+'intrinsic_sizing.go',L+'length_utils.go',L+'min_max_sizing.go'])
a('C20','Quirks-mode percentage heights',1,'O',3,'C10 C19',[H+'parser.go',H+'dom.go',L+'length_utils.go',L+'block_layout.go',L+'constraint_space.go'])
a('C21','Popover API and :popover-open',1,'O',3,'C11',CA+[J+'dom.go',C+'matcher.go'])
a('C22','Frame scripting on one event loop',2,'O',5,'C18',[J+'child_frame.go',J+'engine.go',J+'event_loop.go',L+'engine.go'])
a('C23','Hover and testdriver actions',1,'O',4,'C21 C10',[C+'matcher.go',J+'event_target.go','pkg/visualtest'])
a('C24','Scroll snap for ::column',1,'O',4,'C15',ST+[J+'dom.go',J+'snap_coordinator.go+'])
# P paint/grid
a('P1','Grid row contribution re-measure',1,'S',1,'',[L+'grid_track_sizing_algorithm.go'])
a('P2','PaintGroup on ruby sub-lines',2,'S',1,'',[L+'inline_layout_ruby.go'])
a('P3','border-image default object size; gradient stop units',3,'S',1,'',[R+'nine_piece_image_painter.go',R+'gradient.go'])
a('P4','Abspos baseline must not stretch',1,'S',1,'',[L+'out_of_flow_layout.go'])
a('P5','Floats in a zero-width container',3,'O',1,'',[L+'exclusion_space.go'])
a('P6','Opacity groups with out-of-flow children; empty inline stacking context',2,'O',3,'T1',RN+[R+'paint_layer.go',R+'clip_paint_property_node.go'])
a('P7','Highlight geometry in RTL and sideways-lr',5,'O',3,'P6',RN+[R+'selection_paint.go'])
a('P8','Bidi split of the ellipsis string',2,'O',2,'T14 S2',[L+'line_truncator.go'])
a('P9','Inline box background extent (with LOU-888/960/963)',1,'O',4,'P7 S3',IL+RN+[L+'inline_layout_ruby.go',R+'selection_paint.go',R+'frame_caret.go'])
a('P10','Grid fragmentation',2,'O',5,'P1 T1',[L+'grid_layout.go',L+'grid_track_sizing_algorithm.go',L+'grid_break_token_data.go+'])
a('P11','Subgrid',1,'O',5,'P10',[L+'grid_layout.go',L+'grid_track_sizing_algorithm.go',L+'grid_sizing_tree.go+'])
a('P12','SVG foreignObject',2,'O',4,'C19 S3',TB+[L+'svg/svg_node.go',L+'svg/svg_container.go',R+'svg_container_painter.go',R+'paint_layer.go'])
a('P13','Color scheme passed into SVG images',2,'S',2,'C5 S3',CA+RN+[C+'media_values.go',L+'svg/svg_image.go',R+'svg_image.go'])
a('P14','Top layer and ::backdrop',1,'O',3,'C21 P12',TB+[R+'paint_layer.go'])
by={x['id']:x for x in I}
assert sum(x['n'] for x in I)==505,sum(x['n'] for x in I)
succ=collections.defaultdict(list)
for x in I:
    for d in x['d']: succ[d].append(x['id'])
from functools import lru_cache
@lru_cache(None)
def cp(i): return by[i]['s']+max([cp(j) for j in succ[i]],default=0)
def area(i): return i[0]
def sched(K=4):
    t=0;done=set();run=[];lanes=[None]*K;last=['']*K;out=[];todo=set(by)
    while todo or run:
        locked=set(f for r in run for f in by[r[1]]['f'])
        ready=sorted([i for i in todo if all(d in done for d in by[i]['d'])],key=lambda i:(-(cp(i)+by[i]['n']/by[i]['s']),i))
        for i in ready:
            free=[k for k in range(K) if lanes[k] is None]
            if not free: break
            if set(by[i]['f'])&locked: continue
            k=min(free,key=lambda k:(last[k]!=area(i),last[k]!='',k))
            lanes[k]=i;last[k]=area(i);heapq.heappush(run,(t+by[i]['s'],i,k));out.append((k,i,t,t+by[i]['s']));locked|=set(by[i]['f']);todo.discard(i)
        t,i,k=heapq.heappop(run);done.add(i);lanes[k]=None
        while run and run[0][0]==t: _,i,k=heapq.heappop(run);done.add(i);lanes[k]=None
    return out,t
if __name__=='__main__':
    out,t=sched()
    for (k1,i1,a1,b1),(k2,i2,a2,b2) in itertools.combinations(out,2):
        if a1<b2 and a2<b1: assert not set(by[i1]['f'])&set(by[i2]['f']),(i1,i2)
    for k,i,s,e in out:
        for d in by[i]['d']: assert next(o for o in out if o[1]==d)[3]<=s
    print('items',len(I),'end',t,'work',sum(x['s'] for x in I),'critical path',max(cp(i) for i in by),'util',sum(x['s'] for x in I)/(4*t))
    for k in range(4): print('LANE',k+1,'  '.join(f'{i}[{s}-{e}]{by[i]["m"]}' for kk,i,s,e in out if kk==k))
    cum=0
    for tt in range(0,t+1,5): print(tt,sum(by[i]['n'] for _,i,s,e in out if e<=tt))
    print(collections.Counter(x['m'] for x in I), 'tests by model',{m:sum(x['n'] for x in I if x['m']==m) for m in 'OS'})
