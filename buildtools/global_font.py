"""Create Orbit World from local Noto fonts. Run from source root.
Requires fonttools, uharfbuzz, and fonts-noto-core. No network needed.
Tamil consonant + vowel clusters are shaped at build time. Combining
them into single glyphs lets the native CPU renderer use shaped forms
without a browser or an installed HarfBuzz library on the player's PC.
"""
from pathlib import Path
import sys
import uharfbuzz as hb
from fontTools.ttLib import TTFont
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.pens.transformPen import TransformPen
from fontTools.pens.recordingPen import DecomposingRecordingPen
from fontTools.ttLib.tables._c_m_a_p import CmapSubtable

root = Path(sys.argv[1] if len(sys.argv) > 1 else '/usr/share/fonts/truetype/noto')
font = TTFont(root/'NotoSans-Bold.ttf', recalcTimestamp=False)
source = root/'NotoSansTamil-Bold.ttf'
tamil = TTFont(source)
s = hb.Font(hb.Face(source.read_bytes()))
assert font['head'].unitsPerEm == tamil['head'].unitsPerEm
gs = tamil.getGlyphSet()
forms = {}
extra = {}
def add(text, code):
    buf = hb.Buffer()
    buf.add_str(text)
    buf.guess_segment_properties()
    hb.shape(s,buf,{'kern': False})
    pen = TTGlyphPen(None)
    x = 0
    for info,p in zip(buf.glyph_infos,buf.glyph_positions):
        if not info.codepoint: return
        g = gs[tamil.getGlyphName(info.codepoint)]
        rec=DecomposingRecordingPen(gs)
        g.draw(rec)
        rec.replay(TransformPen(pen,(1,0,0,1,x+p.x_offset,p.y_offset)))
        x += p.x_advance
    name = f'orb{code:04X}'
    glyph=pen.glyph()
    glyph.recalcBounds(font['glyf'])
    font['glyf'][name]=glyph
    font['hmtx'][name]=(x,glyph.xMin)
    extra[code]=name
    if len(text)>1: forms[text]=chr(code)

for cp in sorted(tamil.getBestCmap()):
    if 0xb80 <= cp < 0xc00 and cp < 0xbbe or 0xbe6 <= cp < 0xc00:
        add(chr(cp),cp)
for consonant in list('கஙசஜஞடணதநனபமயரறலளழவஶஷஸஹ') + ['க்ஷ','ஶ்ர','ஸ்ர']:
    for vowel in ([''] if len(consonant)>1 else []) + list('ாிீுூெேைொோௌ்') + ['ொ','ோ','ௌ']:
        add(consonant+vowel,0xe000+len(forms))
for table in font['cmap'].tables:
    if table.isUnicode() and table.format in (4,12): table.cmap.update(extra)
for tag in ('GSUB','GPOS','GDEF'):
    if tag in font: del font[tag]
for r in font['name'].names:
    if r.nameID in (1,3,4,6,16):
        r.string = ('MC1271World-Bold' if r.nameID == 6 else 'MC1271 World').encode(r.getEncoding())
font.save('assets/World.ttf')
Path('assets/tamil.tsv').write_text(''.join(t+'\t'+g+'\n'for t,g in forms.items()),encoding='utf-8')
