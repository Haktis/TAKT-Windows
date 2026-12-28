// Look through the back of a real stop. Every blade is tangent to the
// current aperture. Its separation from the next blade changes with focus.
vec3 diaphragm(vec2 v,float spin,float grain,float gleam,float aa){
  float r=length(v);
  float a=atan(v.x,-v.y);
  float press=shutter.x;
  vec3 dark=vec3(.026,.011,.016);
  vec3 tone=dark;
  float iris=170.-39.*press-94.*shutter.y;
  float inside=1.-ease(iris-2.,iris+1.,r);
  float shade=bell((r-181.)/56.);
  tone+=red*.038*shade+rose*.12*bell((r-196.)/10.);
  if(r>iris-2. && r<209.){
    float angle=a+spin+acos(min(1.,iris/max(r,1.)));
    float blade=fract(angle*(12./6.28318530718));
    float edge=(1.-blade)*.524*r;
    float rim=band(edge,1.,aa+.57);
    float source=.4+.6*sq(cos(a+.47+spin));
    float light=(.073+.102*blade+.08*bell(edge/9.)+rim*.27)*source;
    float seam=bell((r-iris-8.)/16.);
    tone=dark+(rose*light+red*(.038+seam*.08))*(.91+.14*grain);
    tone+=ivory*gleam*(.72*rim+.15*blade)*source;
    tone*=1.-.6*bell((r-208.)/7.);
  }
  if(r<iris+2.){
    float off=length((v-vec2(-20.,-28.))/vec2(1.,1.16));
    float glass=.083*bell(off/102.)+.085*bell((r-iris+6.)/19.)+.11*bell((r-iris)/6.);
    vec3 screen=vec3(.032,.009,.014)+red*glass;
    screen+=rose*(.020+.016*grain)*bell((r-100.)/85.);
    // The test reticle dies into the edge of the glass.
    vec2 g=v+vec2(0.,31.);
    vec2 dots=abs(mod(g+vec2(10.),vec2(20.))-10.);
    float grid=band(length(dots),.62,aa);
    float line=.8*band(g.x,.37,aa)+.8*band(g.y,.37,aa);
    line+=band(dots.x,.46,aa)*band(g.y,2.4,aa)+band(dots.y,.46,aa)*band(g.x,2.4,aa);
    if(!minimal)screen+=rose*(line*.134+grid*.23)*(1.-ease(93.,164.,length(g)))*(1.-ease(38.,80.,v.y));
    screen+=ivory*.055*gleam*(.5+.5*bell((r-iris)/47.));
    tone=mix(tone,screen,inside);
  }
  float lensEdge=band(r-iris,.64,aa)*.43+band(r-iris+3.,.46,aa)*.2;
  tone+=rose*(lensEdge+.22*band(r-208.,.67,aa)+.13*band(r-211.,.48,aa));
  tone+=red*.054*bell((r-214.)/17.);
  return tone;
}
// Persistent phosphor. A modulated family of periodic traces shares one
// time base. Pressure alters the harmonic and the path of the brightest wire.
vec3 oscillator(vec2 p,float t,float beat,float drive,float aa){
  float r=length(p);
  if(r>132.)return vec3(0.);
  float a=atan(p.y,p.x);
  float w=t*.18+drive;
  float drift=.16*sin(t*.71)+beat*.088;
  float u=a*3.+w+drift;
  float v=a*2.-w*.83;
  vec2 a1=vec2(sin(u),cos(u));
  vec2 a2=vec2(sin(v),cos(v));
  float power=0.,hot=0.;
  float norm=1.+beat*.036+shutter.x*.09;
  for(int j=0;j<28;j++){
    float phase=float(j)*.22439948;
    float s=dot(a1,vec2(cos(phase),sin(phase)));
    float q=dot(a2,vec2(cos(phase*2.),-sin(phase*2.)));
    float path=norm*(70.+(23.+drift*6.)*s+19.*q+3.1*cos(phase*5.+w));
    float dist=abs(r-path);
    float strand=bell(dist/(.45+aa*.65));
    float emission=.38+.62*sq(cos(a*2.+phase*.5-w));
    power+=(strand*.51+.086*bell(dist/3.5))*emission;
    hot+=strand*sq(emission)*(.18+.82*sq(.5+.5*q));
  }
  vec3 wave=red*(.8*power+.09*bell((r-73.)/40.))+rose*.39*power+ivory*hot*.37;
  return wave*(.84+.16*beat);
}
