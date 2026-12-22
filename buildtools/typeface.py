"""Build the original MC1271 Vector display face. Requires only FontTools."""
from pathlib import Path
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen
import math

# Centre lines in a 10 × 12 drafting grid. Short corner chamfers and open joints
# keep the letterforms legible on a moving background.
glyphs = {
'A':'0,12 3,0 7,0 10,12;2,8 8,8',
'B':'0,12 0,0 8,0 10,2 10,4 8,6 0,6;8,6 10,8 10,10 8,12 0,12',
'C':'10,3 10,2 8,0 2,0 0,2 0,10 2,12 8,12 10,10 10,9',
'D':'0,0 7,0 10,3 10,9 7,12 0,12 0,0',
'E':'10,0 0,0 0,12 10,12;0,6 7,6',
'F':'10,0 0,0 0,12;0,6 7,6',
'G':'10,2 8,0 2,0 0,2 0,10 2,12 10,12 10,6 6,6',
'H':'0,0 0,12;10,0 10,12;0,6 10,6',
'I':'0,0 6,0;3,0 3,12;0,12 6,12',
'J':'2,0 10,0 10,10 8,12 2,12 0,10 0,8',
'K':'0,0 0,12;10,0 4,6 0,6;4,6 10,12',
'L':'0,0 0,12 9,12',
'M':'0,12 0,0 2,0 6,7 10,0 12,0 12,12',
'N':'0,12 0,0 1,0 9,12 10,12 10,0',
'O':'2,0 8,0 10,2 10,10 8,12 2,12 0,10 0,2 2,0',
'P':'0,12 0,0 8,0 10,2 10,5 8,7 0,7',
'Q':'2,0 8,0 10,2 10,10 8,12 2,12 0,10 0,2 2,0;6,8 10,12',
'R':'0,12 0,0 8,0 10,2 10,5 8,7 0,7;5,7 10,12',
'S':'10,1 9,0 2,0 0,2 0,5 1,6 9,6 10,7 10,10 8,12 1,12 0,11',
'T':'0,0 10,0;5,0 5,12',
'U':'0,0 0,10 2,12 8,12 10,10 10,0',
'V':'0,0 4,12 6,12 10,0',
'W':'0,0 1,12 3,12 6,6 9,12 11,12 12,0',
'X':'0,0 10,12;0,12 10,0',
'Y':'0,0 5,6 10,0;5,6 5,12',
'Z':'0,0 10,0 10,1 0,11 0,12 10,12',
'0':'2,0 7,0 9,2 9,10 7,12 2,12 0,10 0,2 2,0;3,8 6,4',
'1':'1,3 4,0 5,0 5,12;1,12 9,12',
'2':'0,2 2,0 7,0 9,2 9,5 7,7 2,7 0,9 0,12 9,12',
'3':'0,0 7,0 9,2 9,4 7,6 3,6;7,6 9,8 9,10 7,12 0,12',
'4':'1,0 0,7 9,7;7,2 7,12',
'5':'9,0 0,0 0,6 7,6 9,8 9,10 7,12 0,12',
'6':'8,0 2,0 0,2 0,10 2,12 7,12 9,10 9,8 7,6 0,6',
'7':'0,0 9,0 9,2 3,12',
'8':'2,0 7,0 9,2 9,4 7,6 2,6 0,4 0,2 2,0;2,6 0,8 0,10 2,12 7,12 9,10 9,8 7,6',
'9':'1,12 7,12 9,10 9,2 7,0 2,0 0,2 0,4 2,6 9,6',
'-':'0,6 6,6','/':'0,12 6,0','.':'0,12 0.1,12',':':'0,4 0.1,4;0,10 0.1,10','+':'0,6 8,6;4,2 4,10',
'©':'4,0 8,0 12,4 12,8 8,12 4,12 0,8 0,4 4,0;8,4 7,3 5,3 4,4 4,8 5,9 7,9 8,8',
}
# Original Chinese title, designed on a separate 24 × 24 grid.
glyphs.update({
'星':'3,0 21,0 21,8 3,8 3,0;3,4 21,4;5,11 1,16;4,13 23,13;12,10 12,23;4,18 21,18;0,23 24,23',
'环':'0,2 7,2;0,11 7,11;3,2 3,20;0,22 8,19;10,1 24,1;18,2 14,11 9,16;16,8 16,23;20,10 24,16',
'環':'0,2 6,2;0,11 6,11;3,2 3,20;0,22 7,19;9,0 23,0 23,5 9,5 9,0;14,0 14,5;18,0 18,5;8,8 24,8;10,11 22,11 22,15 10,15 10,11;15,15 8,21;13,18 13,24 17,22;17,16 20,21 24,23;23,17 20,20',
'疾':'13,0 16,3;23,4 5,4 5,17 2,23;0,6 2,10;0,16 5,13;11,7 8,12;10,9 22,9;16,9 15,17 12,21 8,23;7,15 24,15;16,16 19,21 24,23',
'航':'5,0 3,4;0,23 1,17 1,4 9,4 9,23 7,23;0,13 10,12;5,8 6,10;5,16 5,19;15,0 18,4;12,5 24,5;11,23 14,19 14,10 21,10 21,23 24,23 24,20',
})
fb=FontBuilder(1000,isTTF=True)
names={ord(ch):f'uni{ord(ch):04X}' for ch in glyphs}
names[32]='space'
fb.setupGlyphOrder(['.notdef']+list(names.values()))
fb.setupCharacterMap(names)
gs={'.notdef':TTGlyphPen(None).glyph(),'space':TTGlyphPen(None).glyph()}
metrics={'.notdef':(600,0),'space':(310,0)}
for ch,desc in glyphs.items():
    pen=TTGlyphPen(None)
    cn=ord(ch)>255
    unit=34 if cn else 52
    width=(77 if ch=='環' else 95) if cn else (52 if ch=='©' else 119)
    def contour(pts):
        # Coherent winding across overlaps.
        pts=[(int(round(x)),int(round(y))) for x,y in pts]
        if sum(p[0]*q[1]-p[1]*q[0] for p,q in zip(pts,pts[1:]+pts[:1]))>0:pts.reverse()
        pen.moveTo(pts[0])
        for p in pts[1:]:pen.lineTo(p)
        pen.closePath()
    maxX=0
    for path in desc.split(';'):
        pts=[]
        for p in path.split():
            x,y=map(float,p.split(','))
            maxX=max(x,maxX)
            pts.append((x*unit+86, (790 if cn else 687)-y*unit))
        for a,b in zip(pts,pts[1:]):
            dx,dy=b[0]-a[0],b[1]-a[1]
            l=math.hypot(dx,dy)
            vx,vy=dy/l*width/2,-dx/l*width/2
            contour([(a[0]+vx,a[1]+vy),(b[0]+vx,b[1]+vy),(b[0]-vx,b[1]-vy),(a[0]-vx,a[1]-vy)])
        for x,y in pts:
            s=width/2;h=s*.70
            contour([(x-s,y-h),(x-h,y-s),(x+h,y-s),(x+s,y-h),(x+s,y+h),(x+h,y+s),(x-h,y+s),(x-s,y+h)])
    nm=names[ord(ch)]
    gs[nm]=pen.glyph()
    metrics[nm]=(1000 if cn else int((9 if ch.isdigit() else maxX)*unit+202),int(86-width/2))
fb.setupGlyf(gs);fb.setupHorizontalMetrics(metrics)
fb.setupHorizontalHeader(ascent=880,descent=-120)
fb.setupNameTable({'familyName':'MC1271 Vector','styleName':'Bold','uniqueFontIdentifier':'MC1271Vector-Bold-1.1','fullName':'MC1271 Vector Bold','psName':'MC1271Vector-Bold','version':'Version 1.100','designer':'MC1271 STUDIO'})
fb.setupOS2(sTypoAscender=880,sTypoDescender=-120,usWinAscent=880,usWinDescent=120,usWeightClass=700)
fb.setupPost()
fb.save(Path(__file__).resolve().parents[1]/'assets'/'MC1271-Vector.ttf')
