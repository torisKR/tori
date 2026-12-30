"""Generate original Tori vector-like raster UI assets, no external artwork."""
from pathlib import Path
from PIL import Image,ImageDraw
ROOT=Path(__file__).parent.parent / 'generated-tori-brand'
def save(p,img):
 dest=ROOT/p;dest.parent.mkdir(parents=True,exist_ok=True);img.save(dest,optimize=True)
def icon(n=512,alt=False):
 s=n*2; im=Image.new('RGBA',(s,s)); d=ImageDraw.Draw(im)
 def q(coords):return tuple(round(x*s/512) for x in coords)
 bg=(15,25,38,255) if not alt else (17,47,46,255)
 fg=(79,230,196,255) if not alt else (246,202,126,255)
 d.rounded_rectangle(q((22,22,490,490)),radius=round(116*s/512),fill=bg)
 d.rounded_rectangle(q((107,118,405,196)),radius=round(39*s/512),fill=fg)
 d.rounded_rectangle(q((216,149,294,402)),radius=round(38*s/512),fill=fg)
 # Three small independent bot-status indicators, intentionally not a third-party logo.
 for x,a in [(144,255),(190,165),(236,95)]:
  d.ellipse(q((x,430,x+22,452)),fill=(fg[0],fg[1],fg[2],a))
 return im.resize((n,n),Image.Resampling.LANCZOS)
def tray(n=64,white=False,teal=False):
 s=n*4;im=Image.new('RGBA',(s,s));d=ImageDraw.Draw(im)
 c=(79,230,196,255) if teal else (255,255,255,255) if white else (0,0,0,255)
 def q(v):return tuple(round(x*s/64) for x in v)
 d.rounded_rectangle(q((9,11,55,23)),radius=round(6*s/64),fill=c)
 d.rounded_rectangle(q((26,18,38,53)),radius=round(6*s/64),fill=c)
 return im.resize((n,n),Image.Resampling.LANCZOS)
def generic(n=128, kind=0):
 s=n*2; im=Image.new('RGBA',(s,s));d=ImageDraw.Draw(im)
 def q(v):return tuple(round(x*s/128) for x in v)
 d.rounded_rectangle(q((7,7,121,121)),radius=round(25*s/128),fill=(39,53,67,255))
 c=[(120,205,193,255),(181,185,235,255),(235,187,116,255),(199,223,229,255)][kind%4]
 d.rounded_rectangle(q((32,31,96,97)),radius=round(12*s/128),outline=c,width=max(1,s//20))
 d.line(q((42,66,57,50,73,66,88,50)),fill=c,width=max(1,s//17),joint='curve')
 return im.resize((n,n),Image.Resampling.LANCZOS)
theme=Path('desktop-native/internal/theme/assets')
app=Path('desktop-native/internal/app')
for f,a in [('alma-icon.png',False),('appicon-default.png',False),('appicon-alt1.png',True)]:
 save(theme/f,icon(512,a))
save(theme/'openclaw.png',generic(128,0))
for f,a in [('alma.png',False),('alma-alt1.png',True)]:
 save(app/'menus_assets'/f,icon(256,a))
save(app/'menus_assets'/'almaTrayTemplate@2x.png',tray(64))
save(app/'menus_assets'/'almaTrayTemplateDark@2x.png',tray(64,white=True))
save(app/'menus_assets'/'almaTray@2x.png',tray(64,teal=True))
save(app/'hds_assets'/'alma-icon.png',icon(256))
for i,f in enumerate(['herdr-icon.png','codex.png','codex-mask.png','agy.png']):
 save(app/'hds_assets'/f,generic(128,i))
# The only devicon is an original generic code glyph. Existing renderer returns nil
# for unavailable per-language third-party logo files.
svg=ROOT/app/'devicons'/'generic.svg';svg.parent.mkdir(parents=True,exist_ok=True)
svg.write_text('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="7" fill="#263642"/><path d="m12 9-7 7 7 7m8-14 7 7-7 7" fill="none" stroke="#4fe6c4" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"/></svg>\n')
print('generated',len([x for x in ROOT.rglob('*') if x.is_file()]),'original non-audio assets')
