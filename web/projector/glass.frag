#version 300 es
precision highp float;
precision highp int;
out vec4 fragColor;
uniform sampler2D negative, still;
uniform vec2 printSize;
uniform mat3 tint;
uniform vec2 res;
uniform vec4 rings;   // outer radius, drum radius, frame spacing, gate centre
uniform vec4 drive;   // travel, instantaneous speed in teeth/s, counter turn, contraction
uniform vec2 pulse;   // elapsed, independent heartbeat
uniform vec4 glareA, glareB;  // centre, intensity, width, tilt
uniform vec4 bench;
uniform vec2 shutter;
uniform int signalMode;
uniform vec2 crop;
uniform vec4 plane;   // depth, pressure, bearing, glass width
uniform vec3 film;    // frame height, aperture, light in the gate
uniform int slots[9];
uniform bool popularOn;
uniform float perforate;
uniform int reels[27],lastFrame;
uniform vec2 change;
uniform vec4 lanes[3]; // tooth radius, pitch, height, index
uniform vec3 focus[3]; // magnification, visibility, contact
uniform vec4 rig;    // axle angle, radius, inside edge, menu travel
uniform vec3 scales; // minutes under the head, end of film, row displacement
uniform vec3 black;
uniform bool desktop;
uniform bool minimal;
uniform vec3 panel,contact;
uniform vec3 red,rose,ivory;
uniform vec4 grip; // arc length, visibility, compression, horizontal travel
float sat(float v){return clamp(v,0.,1.);}
float ease(float a,float b,float v){float k=sat((v-a)/(b-a));return k*k*(3.-2.*k);}
float sq(float a){return a*a;}
float bell(float a){return exp(-a*a);}
// This is an illumination term, never painted on its own. Only the etched
// divisions, the silver in the stock and the glass bevels can reflect it.
float catchLight(vec4 source,vec2 p){
  if(source.y<=.001)return 0.;
  float u=(p.x-source.x+source.w*(p.y-508.))/source.z;
  return source.y*(.77*bell(u)+.27*bell(u*.42)+.23*bell((u-1.42)*3.1));
}
float band(float x,float w,float aa){return 1.-smoothstep(w-aa,w+aa,abs(x));}
float noise(vec2 p){
  vec3 q=fract(vec3(p.xyx)*vec3(.1031,.103,.0973));
  q+=dot(q,q.yzx+33.33);
  return fract((q.x+q.y)*q.z);
}
int atTooth(float n){return slots[int(mod(n,9.))];}
vec3 expose(int id, vec2 uv, float bias){
  if(id<0)return vec3(0.);
  vec2 origin=vec2(float(id%4),floor(float(id)/4.));
  return texture(negative,(origin+mix(vec2(.012),vec2(.988),clamp(uv,vec2(0.),vec2(1.))))/vec2(4.,8.),bias).rgb;
}
float ecg(float x){
  float tri=0.;
  if (x>-24. && x<-13.)tri=-7.*(x+24.)/11.;
  else if(x>=-13. && x<0.)tri=62.+69.*x/13.;
  else if(x>=0. && x<10.)tri=62.-83.*x/10.;
  else if(x>=10. && x<21.)tri=-21.*(21.-x)/11.;
  return tri+7.*bell((x+49.)/12.)+10.*bell((x-42.)/14.)+1.6*bell((x-69.)/6.);
}
float segment(vec2 v,vec2 a,vec2 b){
  vec2 dir=b-a;
  vec2 diff=v-a;
  return length(diff-dir*sat(dot(diff,dir)/dot(dir,dir)));
}
float filament(float now,float x,float amp){
  float dy=abs(now+ecg(x)*amp);
  if(abs(x)>32.)return dy;
  vec2 v=vec2(x,now);
  vec2 p1=vec2(-24.,-.1*amp),p2=vec2(-13.,7.*amp),p3=vec2(0.,-62.*amp);
  vec2 p4=vec2(10.,21.*amp),p5=vec2(21.,-1.*amp);
  float near=min(min(segment(v,p1,p2),segment(v,p2,p3)),min(segment(v,p3,p4),segment(v,p4,p5)));
  return (x< -24. || x>21.)?min(near,dy):near;
}
float graduated(float s,float d,float space,float a,float b,float aa) {
  float tooth=floor(s/space+.5);
  float high=step(9.49,mod(tooth-.5,10.));
  float med=step(4.49,mod(tooth-.5,5.));
  float l=b*(.23+.32*med+.45*high);
  return band(d-a-l*.5,l*.5,.6)*band(s-tooth*space,.42+high*.46,aa)*(.49+.26*med+.25*high);
}
/*DIAPHRAGM*/
void main() {
  float px=plane.w/res.x;
  float height=res.y*px;
  vec2 q=vec2(gl_FragCoord.x-res.x*.5, res.y-gl_FragCoord.y)*px;
  q.y-=(height-900.)*.5;
  q.x-=grip.w;
  float W=plane.w;
  float t=pulse.x, beat=pulse.y;
  float grain=noise(floor(gl_FragCoord.xy));
  float sweep=noise(floor(gl_FragCoord.xy)+vec2(251.,137.)*floor(18.*t));
  float scan=sin(gl_FragCoord.y*2.0943951);
  float pos=drive.x, vel=drive.y, wind=drive.z, breath=drive.w;
  float depth=plane.x, heat=plane.y, crest=plane.z;
  float strength=film.z;
  float ap=1.-ease(.35,.91,depth);
  float r=rig.y, r2=rings.y, stepSize=rings.z, door=rig.w;
  float lid=film.y;
  float mid=rings.w+136.*lid+door*290., fh=film.x;
  vec2 p=q;
  // Everything shares a pivot. A descending plane travels past the viewer.
  float bank=wind*.024+depth*.34;
  vec2 hub=vec2(0.,mid+r2);
  vec2 rel=(q-hub)/(1.+.38*depth+breath*.017);
  p=hub+mat2(cos(bank),-sin(bank),sin(bank),cos(bank))*rel;
  float x=p.x,y=p.y;
  vec2 axis=mat2(cos(rig.x),-sin(rig.x),sin(rig.x),cos(rig.x))*(p-vec2(0.,477.));
  vec2 mc=vec2(axis.x,rig.z+r-axis.y);
  float d=r-length(mc);
  float a=atan(mc.x,mc.y)*r;
  vec2 dc=vec2(x,r2+mid-y);
  float m=r2-length(dc), s=atan(dc.x,dc.y)*r2;
  s+=door*stepSize*2.85;
  float face=s/stepSize;
  float n=floor(pos+face+.5), j=n-pos, fx=pos+face-n;
  float mainIdx=floor(pos+.5);
  int selected=atTooth(mainIdx);
  float peakS=asin(clamp(crest/r,-.92,.92))*r;
  float gleam=min(1.,catchLight(glareA,p)+catchLight(glareB,p));
  float vent=sat(abs(vel)*.095);
  float radiusNorm=abs(x)/W;
  float dither=grain-.5;
  float light=1.+.025*scan+.04*dither;
  vec3 col=desktop ? vec3(0.) : vec3(.004,.002,.003)*(1.-radiusNorm);
  float gripLight=0.;
  // Keep the dye layer independent of the instrument phosphors.
  vec3 dye=vec3(0.);
  // Advancing the drum exposes its neighbour through a travelling slit.
  if(bench.x<.999 && ((d>-8. && m < -fh*.5-5.) || depth>.001)){

    float exposure=(pos-mainIdx);
    float k=abs(exposure);
    vec2 uv=vec2(.5)+(q-vec2(0.,389.))/printSize;
    // Place the eye and the light source away from the type.

    uv.x+=.088*exposure+wind*.032;
    uv.y+=(q.x/W)*wind*.083+breath*.008;
    float size=crop.x>1.5?max(height,W/crop.y):min(height,W/crop.y);
    vec2 frame=vec2(crop.y,1.)*size;
    vec2 pan=q-vec2(0.,450.);
    vec2 trim=min(vec2(1.),vec2(crop.y*.5625,1.777778/crop.y));
    vec2 inset=vec2(.5)+pan*trim/frame;
    uv=mix(uv,inset,depth);
    vec3 image=texture(still,uv).rgb;
    if(popularOn && change.x<.999){
      float yShift=.103*change.y;
      float dissolve=ease(.03,.94,change.x+change.y*(q.y-322.)*.00055);
      vec3 old=expose(lastFrame,uv+vec2(0.,yShift*change.x),.04);
      image=mix(old,texture(still,uv-vec2(0.,yShift*(1.-change.x))).rgb,dissolve);
    }
    float leak=ease(.10,.52,k);
    if(k>.10){
      float dir=sign(exposure);
      float sep=(q.x/W)*dir;
      float w=ease(.24,.76,k+sep*.22);
      vec2 uv2=uv-vec2(.088*dir,0.);
      int nextId=atTooth(mainIdx+dir);
      image=mix(image,expose(nextId,uv2,-.1),w);
    }
    float density=dot(image,vec3(.26,.64,.10));
    vec2 vignette=abs(uv-.5);
    float mask=ease(0.,100.,d)*(1.-ease(-fh*.5-172.,-fh*.5-8.,m));
    if(popularOn)mask*=1.-ease(-322.,-220.,m);
    mask*=1.-bench.x;
    mask*=1.-.88*ease(.08,.73,door);
    mask*=ease(.5,.31,vignette.x)*ease(.5,.29,vignette.y)*ease(.62,.27,length(vignette));
    float gate=ease(128.,282.,y)*ease(720.,517.,y);
    float dim=1.-.42*bell(x/310.)*bell((y-404.)/154.);
    float edge=1.-abs(q.x)/W;
    float wash=density*mask*dim*(.42+.58*gate);
    // Shadowed areas resolve into phosphor dust, with a much paler bloom on highlights.
    float grainDensity=(grain-.5)*.24+(sweep-.5)*.072+.076*scan;
    float print=wash*(1.+grainDensity)+.11*mask*(grain-.5)*sqrt(density);
    vec3 chem=vec3(.124,.058,.063)*print+vec3(.07,.024,.021)*sq(wash);
    dye=.26*image*mask*dim*ap*(1.-ease(.35,.99,lid))*(1.-.32*leak);
    if(desktop){
      // The photograph is printed over the substrate. Adding it to a
      // light desktop base would bleach it, tinting it would invert it.
      dye=.31*(image-black)*mask*dim*ap*(1.-ease(.35,.99,lid))*(1.-.32*leak);
      chem=vec3(.028*print);
    }
    chem*=1.-.27*leak;
    col+=chem*ap*(1.-ease(.35,.99,lid));
    col+=ivory*.109*gleam*wash*wash*ap*(1.-lid);
    float iris=ease(.19,.99,depth);
    if(depth>0.){
      float aperture=ease(.0,.8,depth);
      float field=ease(aperture*700.+78.,aperture*700.-65.,abs(q.y-442.)+.04*abs(q.x));
      vec3 silver=vec3(.95,.83,.76)*density*(.985+.02*scan+.05*dither)+vec3(.039,.008,.013);
      float box=band(pan.x,frame.x*.5,px)*band(pan.y,frame.y*.5,px);
      float amount=box*field*iris*min(1.,edge*1.35);
      col=mix(col,desktop ? vec3(0.) : .30*silver,amount);
      dye=mix(dye,desktop ? image-black : .69*image,amount);
    }
  }
  if(ap>.0001){
    // Recessed rim and its two differently geared scales.
    if(d>-141. && d<106.){
      float sideDoor=bench.x>0.?0.:door;
      float angle=mix(a-peakS,a+scales.z,sideDoor);
      float scroll=a*.86+pos*stepSize*.53+wind*98.+scales.z*.36;
      float side=ease(.543,.30,radiusNorm);
      float li=.38+.62*side;
      float aa=max(.42,px*.62);
      float glint=bell((a-peakS)/119.);
      if(minimal){
        // A single, low-contrast row of cuts runs just outside the pulse.
        float cuts=band(d+17.,2.7,aa)*band(mod(angle+4.5,9.)-4.5,.57,aa);
        col+=ap*li*cuts*(rose*.34*light+ivory*.46*gleam);
      }else{
        float mech=graduated(angle,-d,mix(r*.00436332313,6.1,sideDoor),18.,24.,aa);
        mech+=.36*graduated(scroll,d,4.2,12.,10.,aa);
        float rim=band(d+13.5,.4,aa)*.53+band(d+48.,.45,aa)*.40+band(d+51.,.36,aa)*.17;
        rim+=band(d-9.,.48,aa)*.32+band(d-26.,.36,aa)*.24;
        rim+=band(d+57.,.6,aa)*band(mod(scroll+3.,6.)-3.,.78,aa)*.51;
        float burn=max(0.,sin(angle*.031+1.8))*.035;
        float dots=band(mod(angle+30.5,61.)-30.5,1.08,aa)*band(d+51.,1.2,aa);
        float reflection=.16*bell((d+26.)/21.)+.036*bell((d+48.)/45.);
        float under=bell((d-16.)/15.);
        col+=ap*li*light*(rose*(mech*.47+rim*.59+dots*.41)*(.82+.6*glint)+red*(reflection*(.18+burn)+.024*under));
        col+=ap*li*gleam*(ivory*(.79*mech+.46*rim+.42*dots)+rose*.55*reflection);
      }
      float dist=a-peakS;
      float crestAmp=.78+beat*.31;
      float tremor=sin(dist*.048+t*.82)*.28+sin(dist*.027-t*1.35)*.19;
      // The return control is a short section of the live trace. Each cut
      // disturbs the filament and its ghosts in the same angular coordinates.
      float local=a-grip.x;
      float pressure=grip.z;
      float pad=grip.y*ease(63.,34.,abs(local));
      float tooth=mod(local+2.55,5.1)-2.55;
      if(pad>.001){
        float index=floor(local/5.1+.5);
        float twitch=noise(vec2(index,floor(t*25.)))-.5;
        float flick=noise(vec2(floor(local*1.6),floor(t*32.)))-.5;
        float rib=band(tooth,.6,aa);
        float span=pad*(11.+4.8*cos(.093*local)+pressure*(8.+10.*twitch));
        float scatter=(3.6*twitch+2.25*flick)*pressure;
        float cutout=band(d+scatter,.96+span,1.2);
        if(desktop){
          // Lay the brass ribs over the finished trace. The desktop
          // colour matrix must never blend them back into its accent.
          gripLight=pad*cutout*(rib*(1.12+.35*pressure)+(.34+.23*pressure)*bell(tooth/1.49));
          gripLight+=pad*.16*bell(d/(span+5.));
        }else{
          float returning=ease(.1,.76,door);
          vec3 brass=mix(rose,vec3(1.,.86,.34),returning);
          vec3 halo=mix(red,vec3(1.,.6,.12),returning);
          col+=pad*(brass*(.64+.33*pressure)*rib*cutout+
            halo*(.25+.38*pressure)*cutout*bell(tooth/1.49));
          col+=pad*ivory*.53*band(abs(d)-span,.7,aa)*rib;
        }
        tremor+=pad*(1.9*sin(local*1.232)+scatter*2.9);
      }
      float delta=filament(d+tremor,dist,crestAmp);
      float echoes=0.;
      float charge=bell((dist-1320.*(mod(t+1.6,5.91)-1.51))/91.);
      float diffuse=.20+.8*side;
      float ghostSpread=3.0+1.35*sin(a*.017-t*1.56)+.65*vent+pad*(.68+3.3*pressure);
      for(int l=1;l<=3;l++){
        if(minimal&&l>1)break;
        float f=float(l),offset=f*ghostSpread;
        float dd=filament(d+offset,dist-3.8*f,crestAmp*(1.-f*.075));
        float other=filament(d-offset*.72,dist+1.88*f,crestAmp*(1.-f*.058));
        float strength2=.29/(.42+f);
        echoes+=(band(dd,.6,aa)+band(other,.5,aa))*strength2*(.49+.51*step(.22,fract((a+f)*.225)));
      }
      float core=band(delta,.95,max(.75,px*.64))+.28*bell(delta/2.5);
      float soft=.27*exp(-abs(delta)*.28)+.15*exp(-abs(delta)*.055);
      float alive=1.+charge*1.8+gleam*.37+beat*glint*.7+pad*(.13+.42*pressure);
      vec3 signal=rose*(echoes*.87+core*.95)+red*(soft+echoes*.41);
      // Let a little amber bleed through the trace between the teeth.
      if(desktop)gripLight=(gripLight+pad*(.73*core+.75*soft+.45*echoes))*ap;
      else signal=mix(signal,signal*vec3(1.,1.61,.64),pad*ease(.1,.76,door));
      signal+=ivory*bell(delta/.93)*(.44+.5*glint+.72*charge);
      col+=signal*(.75+.25*diffuse)*ap*light*alive;
    }
    // The print, its exposure marks, and the gate all live in polar space.
    ap*=1.-ease(.52,.986,lid);
    ap*=1.-ease(.10,.71,door);
    // A single polar lookup determines which of the three tracks is exposed.
    // They turn around one axle, at different pitches. Dark gaps cost no samples.
    float full=1.,hover=0.;
    int lane=-1;
    if(popularOn && ap>.001){
      float radial=r2-m;
      float delta=0.,gap=9999.;
      for(int k=0;k<3;k++){
        float offset=lanes[k].x-radial;
        float outside=abs(offset)-lanes[k].z*.5-26.*focus[k].x;
        if(outside<gap){
          lane=k;delta=offset;gap=outside;
        }
      }
      vec4 reel=lanes[lane];
      full=focus[lane].x;
      hover=focus[lane].z;
      ap*=focus[lane].y;
      m=delta;s=s*reel.x/r2;
      stepSize=reel.y;fh=reel.z;pos=reel.w;
      face=s/stepSize;n=floor(pos+face+.5);j=n-pos;fx=pos+face-n;
    }
    float edge=abs(fx)*stepSize;
    float fa=abs(face);
    float atGate=bell(j/.54)*full;
    float endFade=ease(4.46,3.54,fa)*ease(.548,.347,radiusNorm);
    float dormant=1.-full;
    float opening=1.;
    if(popularOn){
      opening=mix(ease(53.,126.,abs(s)),1.,full);
      endFade*=mix(.68+.29*hover,1.,full);
    }
    float v=m/fh+.5;
    float aa=max(px*.66,.5);
    float rim=.5*stepSize-6.+dormant*2.7;
    float outside=abs(m)-fh*.5;
    if(outside<48. && endFade>.002 && ap>.001){
      vec3 base=vec3(.029,.012,.017);
      float mask=band(m,fh*.5+21.,aa);
      col=mix(col,desktop ? vec3(0.) : base,ap*endFade*mask);
      if(desktop)dye=mix(dye,panel-black,ap*endFade*mask);
      float ink=.4+.6*exp(-fa*.83);
      if(outside<1.6 && edge<rim+2.){
        int frameId=popularOn?reels[9*lane+int(mod(n,9.))]:atTooth(n);
        vec3 emulsion=expose(frameId,vec2(fx*stepSize/(2.*rim)+.5,v),-.32);
        float photo=dot(emulsion,vec3(.26,.64,.10));
        float level=.52+.21*atGate-.042*min(fa,4.);
        vec3 toner=mix(vec3(.79,.34,.31),vec3(1.,.815,.688),atGate);
        float frame=(.16+.84*photo)*(.95+.09*dither+.025*scan);
        vec3 silver=toner*frame*level*light;
        silver+=vec3(.066,.009,.011)*(1.-photo)+atGate*.092*vec3(1.,.54,.37);
        silver*=.91+.09*atGate+.09*strength*atGate;
        silver+=ivory*gleam*photo*(.13+.16*photo+.06*atGate);
        float rect=band(edge,rim,aa)*band(m,fh*.5,aa);
        silver*=frameId<0?.12:1.-dormant*.23;
        float strengthDye=.59+.13*atGate;
        float coverage=rect*endFade*ap*opening;
        if(desktop){
          vec3 photoInk=mix(emulsion,vec3(photo),.10)*light;
          col=mix(col,vec3(0.),coverage);
          dye=mix(dye,photoInk-black,coverage*(frameId<0?0.:level+.14));
        }else{
          col=mix(col,silver*(1.-strengthDye),coverage);
          dye=mix(dye,(.064+.97*emulsion)*(level+.15)*strengthDye*light,coverage);
        }
      }
      if(popularOn && perforate>0. && full>.95 && fa<.52){
        float tooth=face*13.;
        vec2 loc=vec2((tooth-round(tooth))*(stepSize/13.),m-.5*fh-10.5);
        float glow=ease(0.,1.3,perforate*7.3-abs(round(tooth)));
        col+=ap*glow*(ivory*band(loc.x,4.,aa)*band(loc.y,2.,aa)+red*.6*bell(length(loc)/6.));
      }
      if(!minimal){
        float rimScale=1.-dormant*.49;
        float hole=band(outside-10.5*rimScale,2.4*rimScale,aa)*band(mod(fx*13.+.5,1.)-.5,.209,aa*13./stepSize);
        if(popularOn&&m<0.)hole*=1.-full*(1.-ease(84.,140.,abs(j)*stepSize))*(1.-ease(10.,15.,edge));
        float ruled=band(outside-19.*rimScale,.41,aa)+band(outside-23.*rimScale,.28,aa)*.37;
        float tiny=graduated(s+pos*stepSize,m,stepSize/37.,fh*.5+29.,13.,aa);
        if(popularOn){
          float marks=ease(.12,.28,abs(fx))*ease(62.,124.,abs(s));
          tiny=full*marks*graduated(s+pos*stepSize,-m,stepSize/48.,fh*.5+27.,12.,aa);
          tiny+=full*ease(25.,57.,abs(s))*graduated(s+pos*stepSize,m,stepSize/51.,fh*.5+29.,10.,aa)*.53;
        }
        float sideLight=(.15+.34*ink+.25*atGate+.2*heat)*endFade;
        col+=ap*sideLight*(rose*(hole*.73+ruled*.53+tiny*.4)+red*(bell((outside-11.)/9.)*.106));
        col+=ap*endFade*gleam*(ivory*(hole*.69+ruled*.52+.41*tiny)+rose*.066*bell((outside-11.)/11.));
      }
      float width=stepSize*.5-1.6;
      float gateS=abs(s)-width;
      float gateY=outside-4.;
      float len=17.+4.*strength;
      float frameEdge=band(gateS,1.,aa)*band(gateY+len*.5,len*.5+1.,aa)+
          band(gateY,1.,aa)*band(gateS+len*.5,len*.5+1.,aa);
      float focus=bell((abs(gateS)+abs(gateY))/14.);
      col+=ap*full*(frameEdge*.91*ivory+red*focus*(.29+.48*strength)+ivory*gleam*focus*.63);
    }
    if(!popularOn&&!minimal){
      if(m < -fh*.5 - 23.){
        float outer=-m-fh*.5;
        float mm=s+scales.x*10.;
        float slots2=graduated(mm,-m,5.,fh*.5+30.,22.,aa)*step(.0,mm)*step(mm,scales.y*10.);
        float edge2=band(outer-58.,.38,aa)*.18+band(outer-65.,.4,aa)*.17;
        float window=ease(.52,.28,radiusNorm);
        col+=ap*rose*(.31*slots2+edge2)*window*(.7+.3*abs(sin(s*.013))+2.55*gleam);
      }
      float spread=band(s,1.1,aa)*band(m+fh*.5+41.,16.,aa);
      col+=ap*(ivory*.86*spread+red*.41*bell(s/4.)*band(m+fh*.5+41.,19.,2.));
      col+=ap*red*.024*bell((m+fh*.5+37.)/21.)*bell(s/(.32*W));
      col+=ap*gleam*ivory*.31*bell(s/4.)*band(m+fh*.5+41.,19.,2.);
    }
  }
  if(bench.x>.001){
    vec2 local=vec2(q.x,q.y-bench.y)/bench.z;
    float radius=length(local);
    col+=red*bench.x*(.011+.015*grain)*bell((radius-182.)/240.);
    if(radius<248.){
      float aaf=max(.56,.64*px/bench.z);
      vec3 glass=diaphragm(local,bench.w,grain,gleam,aaf);
      if(signalMode==1&&radius<168.){
        vec2 point=(local+vec2(0.,38.))*1.16;
        glass+=oscillator(point,t,beat,bench.w,aaf)*ease(167.,142.,radius)*(1.-shutter.y);
      }
      col=mix(col,glass*light,ease(245.,218.,radius)*bench.x);
      if(desktop)dye=mix(dye,(panel-black)*.63,ease(245.,218.,radius)*bench.x);
    }
  }
  float grainLight=.016*dither+.008*(sweep-.5);
  if(!desktop)col+=grainLight;
  vec3 result=black+dye+clamp(col,0.,1.)*tint;
  if(desktop)result=mix(result,contact,sat(gripLight))+grainLight;
  fragColor=vec4(result,1.);
}
