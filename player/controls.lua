-- Native mpv overlay for TAKT. The controller sends a closed set of settings
-- over IPC. It never writes to the user's mpv profile.
local mp, utils = require 'mp', require 'mp.utils'
local get, set, command = mp.get_property_native, mp.set_property_native, mp.commandv
local min, max, floor, abs = math.min, math.max, math.floor, math.abs
local function clamp(n,lo,hi) return max(lo,min(hi,n)) end
local function round(n) return floor(n+.5) end
local function clock() return mp.get_time() end
local function human(t)
    t = max(0,floor(t or 0))
    return string.format('%02d:%02d:%02d',floor(t/3600),floor(t/60)%60,t%60)
end
local function text(s,n)
    s = tostring(s or ''):gsub('[\r\n]',' ')
    local j = 0
    if n then
        for i in s:gmatch('()[%z\1-\127\194-\244]') do
            j = j+1
            if j>n then return s:sub(1,i-1)..'…' end
        end
    end
    return s
end
local c = {volume=100,scale='Fit',zoom=0,compressor='Off',subDelay=0,subScale=1,subPos=100,audioDelay=0,restyle=false}
local cfg, ready = {files={}}, false
local classic, minimal, dpi = false, false, 1
local menu, disappearing, timer
local message, untilMessage, untilBar = '',0,0
local lastX,lastY = -100,-100
-- Independent ASS layers keep cached lettering out of the animation loop.
local function layer(z)
    local o=mp.create_osd_overlay('ass-events')
    o.z=z
    return o
end
local plate,dial,hud=layer(10),layer(11),layer(12)
local W,H,R = 1920,1080,1
local draw, wake, panel, adjust, choose
local function store()
    if menu then menu.dirty=true end
    set('user-data/takt-controls', c)
end
local function notice(msg)
    message,untilMessage = msg,clock()+1.1
    wake()
end
local function picture()
    set('video-crop',c.scale=='Trim' and c.crop or '')
    set('panscan',c.scale=='Fill' and 1 or 0)
    set('video-zoom',c.scale=='Custom' and c.zoom or 0)
    store()
end
local function subtitles()
    set('sub-delay',c.subDelay)
    set('sub-pos',c.subPos)
    set('sub-ass-override',c.restyle and 'force' or (c.subScale~=1 and 'scale' or 'no'))
    set('sub-scale',c.subScale)
    set('audio-delay',c.audioDelay)
    store()
end
local filters = {
    Gentle='acompressor=threshold=0.25:ratio=2.5:attack=15:release=280:makeup=1.6',
    Night='acompressor=threshold=0.08:ratio=5:attack=6:release=380:makeup=2.4'
}
local function audio()
    -- Amplify inside the filter chain so the limiter sees the boosted signal.
    local chain = {}
    if filters[c.compressor] then table.insert(chain,filters[c.compressor]) end
    if c.volume>100 then table.insert(chain,string.format('volume=%.4f',(c.volume/100)^3)) end
    if #chain>0 then
        table.insert(chain,'alimiter=limit=0.97:level=false:latency=true')
        command('af','set','lavfi=['..table.concat(chain,',')..']')
    else command('af','clr','') end
    set('volume',min(100,c.volume))
    store()
end
local function volume(amount)
    c.volume=clamp(c.volume+amount,0,200)
    set('mute',false)
    audio()
    if not menu then notice('VOL  '..c.volume..'%') end
end
local function toggle()
    -- No repeat and no dependence on hovered widget or transition state.
    command('cycle','pause')
end
local function mute()
    command('cycle','mute')
    if menu then menu.dirty=true;wake() else notice(get('mute') and 'MUTE' or 'VOL  '..c.volume..'%') end
end
local function seek(seconds)
    command('seek',tostring(seconds),'relative+exact')
    untilBar=clock()+1.2
    wake()
end
local cachedTracks={}
local function trackDetail(v)
    local parts={}
    local title=text(v.title)
    local lower=title:lower()
    if v.forced and not lower:find('forced',1,true) then parts[#parts+1]='Forced' end
    if v['hearing-impaired'] and not lower:find('sdh',1,true) then parts[#parts+1]='SDH' end
    if title~='' then parts[#parts+1]=title end
    if v.default and #parts==0 then parts[#parts+1]='Default' end
    if v.external then parts[#parts+1]='EXT' end
    if v.codec and lower~=v.codec:lower() then parts[#parts+1]=v.codec:upper() end
    if v.type=='audio' and v['demux-channel-count'] then
        parts[#parts+1]=v['demux-channel-count']..' CH'
    end
    return table.concat(parts,' · ')
end
local function tracks(kind)
    if cachedTracks[kind] then return cachedTracks[kind] end
    local list={}
    local selected=get(kind=='sub' and 'sid' or 'aid')
    if kind=='sub' then list[1]={id='no',lang='OFF',detail='',active=not selected or selected=='no'} end
    for _,v in ipairs(get('track-list',{})) do
        if v.type==kind then
            local lang=string.upper(v.lang or 'UND')
            list[#list+1]={id=v.id,lang=lang,detail=trackDetail(v),active=v.id==selected}
        end
    end
    -- Stream IDs can be sparse. Only count playable tracks; OFF is stop zero.
    local offset=kind=='sub' and 1 or 0
    for i,t in ipairs(list) do
        t.position=string.format('%02d/%02d',i-offset,#list-offset)
        t.short=text(t.lang,5)..' '..t.position
        t.name=t.short..(t.detail~='' and '  '..t.detail or '')
    end
    cachedTracks[kind]=list
    return list
end
local function activeTrack(kind)
    for _,v in ipairs(tracks(kind)) do if v.active then return v end end
end
local function trackLabel(kind)
    local track=activeTrack(kind)
    return track and track.name or 'OFF'
end
local function cycle(list,value,direction)
    for i,v in ipairs(list) do
        if value==v then return list[((i+direction-1)%#list)+1] end
    end
    return list[1]
end
local modes={'Fit','Trim','Fill','Custom'}
local dyn={'Off','Gentle','Night'}
local function changeTrack(kind,direction)
    local list=tracks(kind)
    if #list==0 then return end
    local i=0
    for k,v in ipairs(list) do if v.active then i=k end end
    local t=list[(i+direction-1)%#list+1]
    set(kind=='audio' and 'aid' or 'sid',t.id)
    cachedTracks={}
    if not menu then notice(text(t.name,40)) end
end
local function nameOf(f)
    if f.episode and f.episode>0 then
        return string.format('S%02dE%02d  %s',f.season or 0,f.episode,f.name)
    end
    return f.name
end
local function build(page)
    local rows={}
    local function row(key,label,value,data,active)
        rows[#rows+1]={key=key,label=label,value=value,data=data,active=active}
    end
    if page=='main' then
        row('picture','Picture',c.scale)
        row('audio','Audio',text(trackLabel('audio'),19))
        row('sub','Subtitles',text(trackLabel('sub'),19))
        row('style','Sub style','›')
        row('compressor','Compressor',c.compressor)
        row('volume','Volume',get('mute') and 'Mute' or c.volume..'%')
        row('syncAudio','Audio delay',string.format('%+.2f s',c.audioDelay))
        if #cfg.files>1 then
            local at=1
            for i,f in ipairs(cfg.files) do if f.id==cfg.current then at=i end end
            row('files','Playlist',at..' / '..#cfg.files)
        end
        row('sources','Sources','↗')
        row('quit','EXIT','Q')
    else
        row('back',({style='Sub style',picture='Picture',files='Playlist',sub='Subtitles',audio='Audio',compressor='Compressor'})[page],'Back')
        if page=='audio' or page=='sub' then
            for _,t in ipairs(tracks(page)) do
                row('track',t.lang..'  '..t.detail,nil,t.id,t.active)
                rows[#rows].position=t.position
            end
            if page=='sub' then
                if cfg.canImport then row('import','Import subtitle','+') end
                row('style','Size, position and timing','›')
            end
        elseif page=='files' then
            for _,f in ipairs(cfg.files) do row('file',nameOf(f),nil,f.id,f.id==cfg.current) end
        elseif page=='style' then
            row('subDelay','Delay',string.format('%+.2f s',c.subDelay))
            row('subScale','Text size',round(c.subScale*100)..'%')
            row('subPos','Position',round(c.subPos)..'%')
            row('restyle','Style',c.restyle and 'Override' or 'Authored')
            row('align','Align line to now','-   +')
            row('reset','Reset subtitles')
        elseif page=='picture' then
            for _,v in ipairs(modes) do row('mode',v,nil,v,c.scale==v) end
            row('zoom','Fine zoom',round(100*2^c.zoom)..'%')
        elseif page=='compressor' then
            for _,v in ipairs(dyn) do row('dynamics',v,nil,v,c.compressor==v) end
        end
    end
    return rows
end


-- Angles start at twelve o'clock and increase clockwise. Drawing and
-- input both use this projection, including the corners of a small window.
local pi, sin, cos, atan = math.pi, math.sin, math.cos, math.atan2 or math.atan
local turn = 2*pi
local function polar(x,y,r,a) return x+r*sin(a),y-r*cos(a) end
local function sector(m,i) return (i-1)*turn/#m.rows end
-- The diameter is independent of the shared DPI multiplier. Keep the text
-- and all hit regions in the same local coordinates all the way to the edge.
local labelRadius, centreRadius = 161, 96
local function rowHalfWidth(y) return math.sqrt(212^2-y*y)-17 end
local function screen()
    local w,h=mp.get_osd_size()
    if not w or w<2 or not h or h<2 then return false end
    R=clamp(h/960,.56,1.8)*dpi
    W,H=round(w/R), round(h/R)
    return true
end
local function mouse()
    local x,y=mp.get_mouse_pos()
    return (x or 0)/R,(y or 0)/R
end
local function place(m)
    m.still=nil
    if classic then
        local main=m.page=='main'
        m.count=min(10,#m.rows-(main and 0 or 1))
        m.top=main and 1 or clamp(m.top,2,max(2,#m.rows-m.count+1))
        m.half=34+18*m.count
        m.u=min(1,(W-16)/488,(H-16)/(2*m.half))
        m.x=clamp(m.x,246*m.u,W-246*m.u)
        m.y=clamp(m.y,m.half*m.u,H-m.half*m.u)
        return
    end
    m.u=min(m.page=='main' and .8 or .87,(W-16)/536,(H-16)/536)
    local edge=267*m.u
    m.x,m.y=clamp(m.x,edge,W-edge),clamp(m.y,edge,H-edge)
    m.count=min(7,#m.rows-1)
    m.top=clamp(m.top,2,max(2,#m.rows-m.count+1))
    m.first=11-(m.count-1)*21
end
local function hover(m)
    local x,y=mouse()
    x,y=(x-m.x)/m.u,(y-m.y)/m.u
    if classic then
        if abs(x)>244 or abs(y)>m.half then return nil end
        local at=floor((y+m.half-53)/36)
        if at<0 and m.page~='main' then return 1 end
        if at>=0 and at<m.count then return m.top+at end
        return nil
    end
    local rr=x*x+y*y
    if rr>232^2 then return nil end
    if m.page=='main' then
        if rr<centreRadius^2 then return nil end
        local n=#m.rows
        return round(atan(x,-y)*n/turn)%n+1
    end
    if y < -148 then return 1 end
    local at=round((y-m.first)/42)
    if at>=0 and at<m.count then return m.top+at end
end
local function refresh(m)
    if not m or not m.dirty then return end
    m.rows=build(m.page)
    if (m.selected or 0)>#m.rows then m.selected=nil end
    m.dirty=false
    place(m)
end
local function selectRow(m,i)
    if m.selected~=i then
        m.selected=i
        m.still=nil
        wake()
    end
end
local function close()
    if not menu then return end
    disappearing=menu;menu=nil
    disappearing.shut=clock()
    untilBar=0;wake()
end
panel=function(page,centered)
    screen()
    local x,y=mouse()
    if centered then x,y=W/2,H/2 end
    if menu then x,y=menu.x,menu.y end
    local m={page=page,rows=build(page),x=x,y=y,top=2,start=clock(),switch=menu~=nil}
    m.parent=menu and menu.page=='sub' and page=='style' and 'sub' or 'main'
    place(m)
    if page~='main' then
        for i,r in ipairs(m.rows) do
            if r.active then
                m.top=clamp(i-floor(m.count/2),2,#m.rows-m.count+1)
                m.selected=i
                break
            end
        end
        m.selected=m.selected or (m.count>0 and 2 or 1)
    elseif menu then
        for i,r in ipairs(m.rows) do if r.key==menu.page then m.selected=i end end
    end
    if not menu then untilMessage=0 end
    menu=m;disappearing=nil
    untilBar=0;wake()
end

adjust=function(key,d)
    if key=='picture' then c.scale=cycle(modes,c.scale,d);picture()
    elseif key=='zoom' then c.scale='Custom';c.zoom=clamp(c.zoom+d*.025,-1,1);picture()
    elseif key=='audio' or key=='sub' then changeTrack(key,d)
    elseif key=='compressor' then c.compressor=cycle(dyn,c.compressor,d);audio()
    elseif key=='volume' then volume(2*d)
    elseif key=='syncAudio' then c.audioDelay=clamp(c.audioDelay+d*.05,-30,30);subtitles()
    elseif key=='subDelay' then c.subDelay=clamp(c.subDelay+d*.05,-120,120);subtitles()
    elseif key=='subScale' then c.subScale=clamp(c.subScale+d*.05,.25,3);subtitles()
    elseif key=='subPos' then c.subPos=clamp(c.subPos+d,0,120);subtitles()
    elseif key=='restyle' then c.restyle=not c.restyle;subtitles()
    elseif key=='align' then
        command('sub-step',tostring(d))
        mp.add_timeout(.06,function() c.subDelay=get('sub-delay',0);store();wake() end)
    elseif key=='reset' then c.subDelay=0;c.subScale=1;c.subPos=100;c.restyle=false;subtitles()
    end
    if menu then menu.dirty=true end
    wake()
end
choose=function(r,pointerRow)
    if not r then close();return end
    local k=r.key
    if k=='back' then panel(menu.parent)
    elseif k=='picture' or k=='audio' or k=='sub' or k=='files' or k=='style' or k=='compressor' then panel(k)
    elseif k=='file' then if r.data~=cfg.current then set('user-data/takt-file',r.data) end;close()
    elseif k=='import' then set('user-data/takt-import',clock());close()
    elseif k=='sources' then set('user-data/takt-file',-1);close()
    elseif k=='quit' then command('quit')
    elseif k=='mode' then c.scale=r.data;picture();panel('main')
    elseif k=='dynamics' then c.compressor=r.data;audio();panel('main')
    elseif k=='track' then set(menu.page=='audio' and 'aid' or 'sid',r.data);cachedTracks={};panel('main')
    elseif k=='volume' then mute()
    elseif not pointerRow then adjust(k,1)
    else
        local x=mouse()
        local middle=menu.x
        if classic then
            middle=middle+185*menu.u
        elseif k=='syncAudio' then
            middle=polar(menu.x,menu.y,labelRadius*menu.u,sector(menu,pointerRow))
        elseif k=='align' then
            -- The two marks are right-justified in this row.
            local dy=menu.first+(pointerRow-menu.top)*42
            middle=middle+(rowHalfWidth(dy)-9-25)*menu.u
        end
        adjust(k,x>=middle and 1 or -1)
    end
end

-- The index travels along the lower edge of the same large drum.
local function span() return min(1000,W*.435) end
local function railY(t) return classic and H-56 or H-103+37*(2*t-1)^2 end
local function rail()
    if menu or clock()>=untilBar then return end
    local x,y=mouse()
    local t=(x-W/2)/(2*span())+.5
    if t>=0 and t<=1 and abs(y-railY(t))<23 then return t end
end
local function wheel(d)
    if menu then
        local m=menu
        local i=hover(m)
        if m.page~='main' and #m.rows-1>m.count then
            m.top=clamp(m.top-d,2,#m.rows-m.count+1)
            m.still=nil
            selectRow(m,hover(m))
        elseif i then
            selectRow(m,i)
            adjust(m.rows[i].key,d)
        elseif m.page=='main' then
            selectRow(m,((m.selected or 1)-1-d)%#m.rows+1)
        end
        wake()
    elseif rail() then seek(5*d)
    else volume(2*d) end
end
local function click()
    if menu then
        local i=hover(menu)
        if not classic and not i and menu.page=='main' then
            local x,y=mouse()
            if (x-menu.x)^2+(y-menu.y)^2<(centreRadius*menu.u)^2 then toggle() end
        end
        choose(menu.rows[i or 0],i)
        return
    end
    local at=rail()
    if at then
        command('seek',tostring(at*100),'absolute-percent+exact')
        untilBar=clock()+1.65
        wake()
        return
    end
    toggle()
end
local function right()
    if menu then
        if menu.page=='main' then close() else panel(menu.parent) end
    else panel('main') end
end

-- Only the controls are recoloured. The movie and subtitle renderer keep
-- their own colour management and track styles. ASS ink is BBGGRR.
local bg,panelInk,fg,dim,red,hot,brass='090808','100B18','F0F0EE','B1A69F','4530FF','6759FF','5BBDFF'
local serif,mono='Oranienbaum','PT Mono'
local format,concat=string.format,table.concat
local function applyInks(colors)
    if type(colors)~='table' then return end
    local nextColors={}
    for i,role in ipairs({'base','panel','text','dim','accent','hot','index'}) do
        local hex=colors[role]
        if type(hex)~='string' or not hex:match('^#%x%x%x%x%x%x$') then return end
        nextColors[i]=hex:sub(6,7)..hex:sub(4,5)..hex:sub(2,3)
    end
    bg,panelInk,fg,dim,red,hot,brass=(table.unpack or unpack)(nextColors)
end
local function smooth(t) t=clamp(t,0,1);return t*t*(3-2*t) end
local function ease(t) return 1-(1-clamp(t,0,1))^3 end
local function present(overlay,data)
    if not data or data=='' then
        if not overlay.hidden then overlay:remove();overlay.hidden=true end
        return
    end
    if not overlay.hidden and overlay.res_x==W and overlay.res_y==H and overlay.data==data then return end
    overlay.hidden=false
    overlay.res_x=W;overlay.res_y=H;overlay.data=data
    overlay:update()
end
local out={}
local safe,entries={},0
local function escape(s)
    if not safe[s] then
        if entries>320 then safe={};entries=0 end
        safe[s]=mp.command_native({'escape-ass',s}) or ''
        entries=entries+1
    end
    return safe[s]
end
local function label(x,y,s,color,size,anchor,font,gap,glow)
    if not s or s=='' then return end
    local flare=glow and format('\\bord0.65\\3c&H%s&\\3a&H42&\\blur%.1f',glow,1.35) or ''
    out[#out+1]=format('{\\an%d\\pos(%d,%d)\\bord0\\shad0\\fs%.2f\\fn%s\\fsp%.2f\\1c&H%s&%s}%s',
        anchor or 5,round(x),round(y),size,font or mono,gap or 0,color or fg,flare,escape(s))
end
-- Batch many graduation marks into a single libass drawing per ink.
-- Quarter-unit coordinates retain the hairlines at fractional scaling.
local function vector(path,color,alpha,blur)
    if #path==0 then return end
    if type(path)=='table' then path=concat(path,' ') end
    out[#out+1]=format('{\\an7\\bord0\\shad0\\pos(0,0)\\1c&H%s&\\1a&H%02X&\\blur%.1f\\p3}%s{\\p0}',color,round(clamp(alpha or 0,0,255)),blur or 0,path)
end
local function pt(x,y) return round(4*x)..' '..round(4*y) end
local function disc(x,y,r)
    local k=.552285*r
    return concat({'m',pt(x,y-r),'b',pt(x+k,y-r),pt(x+r,y-k),pt(x+r,y),pt(x+r,y+k),pt(x+k,y+r),pt(x,y+r),
        pt(x-k,y+r),pt(x-r,y+k),pt(x-r,y),pt(x-r,y-k),pt(x-k,y-r),pt(x,y-r)},' ')
end
local function line(x1,y1,x2,y2,weight)
    local dx,dy=x2-x1,y2-y1
    local s=weight/(2*max(.001,math.sqrt(dx*dx+dy*dy)))
    local a,b=-dy*s,dx*s
    return 'm '..pt(x1+a,y1+b)..' l '..pt(x2+a,y2+b)..' '..pt(x2-a,y2-b)..' '..pt(x1-a,y1-b)
end
local function radial(x,y,a,r1,r2,weight)
    local ax,ay=polar(x,y,r1,a)
    local bx,by=polar(x,y,r2,a)
    return line(ax,ay,bx,by,weight)
end
local function arc(x,y,r,a,b,width)
    local n=max(2,math.ceil(abs(b-a)*r/13))
    local path={'m',pt(polar(x,y,r,a)),'l'}
    for i=1,n do path[#path+1]=pt(polar(x,y,r,a+(b-a)*i/n)) end
    for i=n,0,-1 do path[#path+1]=pt(polar(x,y,r-width,a+(b-a)*i/n)) end
    return concat(path,' ')
end
local function ecg(x,y,a,u,color,beat)
    local points={{-31,0},{-23,0},{-17,-3},{-13,0},{-7,0},{-4,5},{0,-16*beat},{4,7},{7,0},{14,0},{21,-3},{27,0},{31,0}}
    local dx,dy=cos(a),sin(a)
    local segments,ax,ay={}
    for _,p in ipairs(points) do
        local bx,by=x+(p[1]*dx-p[2]*dy)*u,y+(p[1]*dy+p[2]*dx)*u
        if ax then segments[#segments+1]=line(ax,ay,bx,by,1.9*u) end
        ax,ay=bx,by
    end
    vector(segments,color,15,3)
    vector(segments,fg)
end
local titles={picture='PICTURE',audio='AUDIO',sub='SUBS',style='SUB SET',compressor='COMP',volume='VOLUME',
    syncAudio='A SYNC',files='FILES',sources='SOURCES',quit='EXIT'}
local function angleFor(m,i)
    if m.page=='main' then return sector(m,i or 1) end
    if not i or i==1 then return 0 end
    return -pi/2-math.asin(clamp((m.first+(i-m.top)*42)/224,-.84,.84))
end
-- Keep the transport in the middle even while a sector is selected.
-- Adjustable values travel with their own labels instead of taking it over.
local function centre(x,y,u)
    local glyph
    if get('pause') then
        glyph='m '..pt(x-11*u,y-20*u)..' l '..pt(x+21*u,y)..' '..pt(x-11*u,y+20*u)
    else
        glyph={line(x-9*u,y-18*u,x-9*u,y+18*u,7*u),line(x+9*u,y-18*u,x+9*u,y+18*u,7*u)}
    end
    vector(glyph,red,minimal and 82 or 38,11*u)
    vector(glyph,hot,42,3*u)
    vector(glyph,fg)
end
local function sectorValue(row)
    local k=row.key
    if k=='sources' or k=='quit' then return end
    if k=='style' then return format('%+d ms',round(1000*c.subDelay)) end
    if k=='audio' or k=='sub' then
        local t=activeTrack(k)
        if t then return t.short,t.detail end
        return 'OFF'
    end
    return row.value
end
local function engraved(m)
    local x,y,u=m.x,m.y,m.u
    local main=m.page=='main'
    out={}
    -- Feather the whole silhouette into the movie. Only the stationary plate
    -- carries the broad blur, never the moving contact.
    vector(disc(x,y,224*u),bg,34,19*u)
    vector(disc(x,y,202*u),panelInk,main and 125 or 64,24*u)
    if main then
        centre(x,y,u)
        local cuts={}
        for i,row in ipairs(m.rows) do
            local a=sector(m,i)
            local selected=m.selected==i
            local col=row.key=='quit' and brass or (selected and fg or dim)
            local tx,ty=polar(x,y,(labelRadius-(selected and 6 or 0))*u,a)
            if not minimal then
                cuts[#cuts+1]=radial(x,y,a+pi/#m.rows,146*u,178*u,1.05*u)
            end
            label(tx,ty,titles[row.key],col,(selected and 22 or 20)*u,5,mono,.98*u,selected and red)
            if selected then
                local value,detail=sectorValue(row)
                if value then
                    local vx,vy=polar(x,y,108*u,a)
                    if abs(cos(a))<.46 then vx,vy=tx,ty+24*u end
                    label(vx,vy,value,hot,18.5*u,5,mono,.25*u)
                end
                if detail and detail~='' then
                    -- Keep the hub clear. Reveal the track legend only while
                    -- its sector is in use, on the same cached layer as the type.
                    local bottom=y+229*u
                    local legend=text(detail,36)
                    out[#out+1]=format('{\\an5\\pos(%d,%d)\\shad0\\fs%.2f\\fn%s\\fsp%.2f\\bord%.2f\\blur%.1f\\1c&H%s&\\3c&H%s&}%s',
                        round(x),round(bottom),21*u,mono,.3*u,7*u,9*u,bg,bg,escape(legend))
                    label(x,bottom,legend,fg,21*u,5,mono,.3*u,bg)
                end
            end
        end
        vector(cuts,red,118)
    else
        local items=m.rows
        local heading=string.upper(items[1].label)
        label(x,y-178*u,heading,m.selected==1 and brass or fg,30*u,5,serif,2.4*u)
        if not minimal then vector(arc(x,y,154*u,-.37,.37,1*u),red,98) end
        for i=m.top,m.top+m.count-1 do
            local row=items[i]
            if row then
                local dy=m.first+(i-m.top)*42
                local half=rowHalfWidth(dy)
                local ty=y+dy*u
                local selected=m.selected==i
                local left,right=x-half*u,x+half*u
                local color=selected and fg or (row.active and hot or dim)
                if row.active then vector(disc(left,ty,3*u),hot) end
                local cols=floor((2*half-26)/(10.8))
                if row.value then cols=cols-#row.value-2 end
                label(left+12*u,ty,text(row.label,max(6,cols)),color,19.5*u,4,mono,.15*u)
                if row.value then label(right-9*u,ty,row.value,selected and hot or fg,18.5*u,6) end
                if selected then
                    local marks={}
                    for _,s in ipairs({-1,1}) do
                        local edge=x+s*(half+9)*u
                        marks[#marks+1]=line(edge,ty-13*u,edge,ty+13*u,1.7*u)
                        for _,v in ipairs({-1,1}) do
                            marks[#marks+1]=line(edge,ty+13*u*v,edge-s*6*u,ty+13*u*v,1.7*u)
                        end
                    end
                    vector(marks,hot)
                end
            end
        end
        if #items-1>m.count then
            local from=(m.top-2)/(#items-1)
            local to=from+m.count/(#items-1)
            vector(arc(x,y,217*u,.9+from*1.34,.9+to*1.34,2*u),hot,15)
        end
        if m.page=='sub' or m.page=='audio' then
            local row=items[m.selected]
            local active=activeTrack(m.page)
            local pos=(row and row.position) or (active and active.position)
            if pos then label(x,y+187*u,pos,dim,18*u,5,mono,1) end
        elseif #items-1>m.count then
            label(x,y+187*u,format('%02d  /  %02d',max(1,(m.selected or m.top)-1),#items-1),dim,17*u,5,mono,1)
        end
    end
    return concat(out,'\n')
end
local function clipEvent(data,x,y,w,h)
    local tag=format('\\clip(%d,%d,%d,%d)',round(x-w),round(y-h),round(x+w),round(y+h))
    return (data:gsub('{\\an','{'..tag..'\\an'))
end
-- The original library's text columns, bracketed actions and folding panel.
-- Both surfaces use the same row model, key bindings and track selection.
local terminal='JetBrains Mono'
local function listFace(m)
    local x,y,u=m.x,m.y,m.u
    local top=y-m.half*u
    local left,right=x-244*u,x+244*u
    local main=m.page=='main'
    out={}
    vector(line(left,y,right,y,2*m.half*u),bg,9)
    vector(line(left,top,right,top,2*u),red)
    vector(line(left,top+45*u,right,top+45*u,u),dim,105)
    local title=main and cfg.title or m.rows[1].label
    label(left+17*u,top+23*u,text(title or 'TAKT',28),fg,20*u,4,terminal)
    local tag=main and '[TAKT]' or '[BACK]'
    label(right-17*u,top+23*u,tag,m.selected==1 and not main and hot or red,18*u,6,terminal)
    for j=0,m.count-1 do
        local i=j+m.top
        local row=m.rows[i]
        local cy=top+(71+36*j)*u
        local focus=m.selected==i
        if focus then
            vector(line(left+u,cy,right-u,cy,35*u),panelInk)
            vector(line(left+2*u,cy-17*u,left+2*u,cy+17*u,3*u),hot)
        end
        local value=row.value
        if row.position then value=row.position end
        if row.key=='syncAudio' or row.key=='align' then value='[−]  [+]' end
        local mark=row.active and '[x]' or focus and '[>]' or (row.position and '' or string.format('%02d',i-(main and 0 or 1)))
        label(left+17*u,cy,mark,(focus or row.active) and hot or dim,16*u,4,terminal)
        label(left+65*u,cy,text(row.label,row.position and 27 or value and 18 or 34),focus and hot or fg,19*u,4,terminal)
        if value then label(right-18*u,cy,text(value,18),focus and fg or hot,17*u,6,terminal) end
    end
    if #m.rows-1>m.count then
        local pitch=m.count*36*u/(#m.rows-1)
        local a=top+53*u+(m.top-2)*pitch
        vector(line(right-3*u,a,right-3*u,a+m.count*pitch,2*u),red)
    end
    return concat(out,'\n')
end
local function paintMenu(m,now)
    local x,y,u=m.x,m.y,m.u
    local opening=cfg.reduced and 1 or clamp((now-m.start)/(m.switch and .145 or .215),0,1)
    local close=m.shut and (cfg.reduced and 1 or clamp((now-m.shut)/.145,0,1)) or 0
    if close==1 then disappearing=nil;present(plate);present(dial);return false end
    if classic then
        m.still=m.still or listFace(m)
        local face=m.still
        if opening<1 or close>0 then
            local f=ease(opening)*(1-close)
            face=clipEvent(face,x,y,248*u*min(1,3*f),m.half*u*max(.008,smooth((f-.28)/.72)))
        end
        present(plate,face)
        present(dial)
        return opening<1 or m.shut
    end
    m.still=m.still or engraved(m)
    local goal=angleFor(m,m.selected)
    if not m.angle then m.angle=goal-.88;m.last=now end
    local d=(goal-m.angle+pi)%turn-pi
    local dt=clamp(now-m.last,0,.1)
    m.last=now
    m.angle=m.angle+d*(1-math.exp(-dt*28))
    if cfg.reduced or abs(d)<.002 then m.angle=goal end
    local a=m.angle-.81*close
    out={}
    if m.selected then
        local tone=m.rows[m.selected].key=='quit' and brass or red
        local radius=(m.page=='main' and 220 or 225)*u
        local tx,ty=polar(x,y,radius,a)
        if minimal then
            vector(disc(tx,ty,4*u),tone,30,4*u)
            vector(disc(tx,ty,2.4*u),fg)
        else
            ecg(tx,ty,a,.82*u,tone,1+min(.42,abs(d)*.7))
        end
    end
    local glass,hand=m.still,concat(out,'\n')
    if opening<1 or close>0 then
        local b=267*u
        local width=b*(1-smooth((close-.35)/.65))
        local height=b*ease(opening)*(1-smooth(close/.8))
        glass=clipEvent(glass,x,y,width,height)
        hand=clipEvent(hand,x,y,width,height)
    end
    present(plate,glass)
    present(dial,hand)
    return opening<1 or m.shut or m.angle~=goal
end

-- Cache the fixed part of the transport. Only the playhead, timecodes
-- and the seek point get submitted again as the movie advances.
local bar,timeline
local function clearBar()
    bar,timeline=nil,nil
end
local function barFace()
    local half=span()
    local left=W/2-half
    if classic then
        out={}
        vector(line(0,H-52,W,H-52,104),bg,14)
        vector(line(0,H-104,W,H-104,1),red)
        label(left,H-81,'[TAKT]',hot,19,4,terminal)
        if half>210 then
            label(left+102,H-81,text(cfg.title,floor((half*2-206)/12)),fg,20,4,terminal)
        end
        label(W-left,H-81,get('mute') and '[MUTE]' or c.volume..'%',hot,19,6,terminal)
        if half>415 then
            local details='[AUDIO] '..text(trackLabel('audio'),20)..'    [SUB] '..text(trackLabel('sub'),20)
            label(W/2,H-26,details,fg,17,5,terminal)
        end
        timeline=line(left,H-56,W-left,H-56,2)
        vector(timeline,dim,74)
        return concat(out,'\n')
    end
    local function curve(offset,height)
        local path={'m',pt(left,railY(0)+offset),'l'}
        for i=1,64 do path[#path+1]=pt(left+2*half*i/64,railY(i/64)+offset) end
        if height then
            for i=64,0,-1 do path[#path+1]=pt(left+2*half*i/64,railY(i/64)+offset+height) end
        else
            path[#path+1]=pt(W,H)
            path[#path+1]=pt(0,H)
        end
        return concat(path,' ')
    end
    out={}
    local shade={'m',pt(0,H),'l'}
    for i=0,64 do
        local x=W*i/64
        shade[#shade+1]=pt(x,railY((x-left)/(2*half))-21)
    end
    shade[#shade+1]=pt(W,H)
    vector(shade,bg,28)
    if not minimal then
        local cuts={}
        local divisions=clamp(round(half/48)*10,30,200)
        for i=0,divisions do
            local t=i/divisions
            local x=left+2*half*t
            local y=railY(t)
            cuts[#cuts+1]=line(x,y-5,x,y-(i%10==0 and 19 or i%5==0 and 14 or 9),i%10==0 and 1.65 or 1)
        end
        vector(cuts,dim,74)
    end
    timeline=curve(-1,2.25)
    vector(timeline,red,112)
    if not minimal then vector(curve(5,1),hot,160) end
    if half>252 then
        local name=cfg.title~='' and cfg.title or 'TAKT'
        local size=clamp((2*half-344)/(.65*max(1,#name)),19,34)
        label(W/2,H-65,text(name:upper(),floor((2*half-352)/(.71*size))),fg,size,5,serif,2.6,red)
    end
    local status=get('mute') and 'MUTE' or c.volume..'%'
    if half>425 then
        local limit=clamp(floor(half/11)-25,12,24)
        local info='AUDIO  '..text(trackLabel('audio'),limit)..'    /    SUB  '..text(trackLabel('sub'),limit)
        label(left,H-19,info,dim,17,4,mono,.45)
        status=c.scale:upper()..'    /    '..c.compressor:upper()..'    /    '..status
    end
    label(W-left,H-19,status,fg,17,6,mono,.45)
    return concat(out,'\n')
end
local function paintBar(now)
    bar=bar or barFace()
    present(plate,bar)
    local half=span()
    local left=W/2-half
    local pos,duration=get('time-pos',0),get('duration',0)
    local played=duration>0 and clamp(pos/duration,0,1) or 0
    local at=rail()
    local x,y=left+2*half*played,railY(played)
    out={}
    if played>0 then
        vector(timeline,hot)
        out[1]=clipEvent(out[1],(x+left)/2,H-80,(x-left)/2,80)
    end
    if classic then
        vector(line(x,y-7,x,y+7,4),hot)
        label(left,H-26,human(pos),fg,19,4,terminal)
        label(W-left,H-26,human(duration),fg,19,6,terminal)
    else
        local beat=cfg.reduced and 1 or .88+.44*math.exp(-((now%1.56-.25)/.116)^2)
        ecg(x,y,atan(74*(2*played-1),half),1.08,red,beat)
        label(left,H-43,human(pos),fg,21,4,mono,1)
        label(W-left,H-43,human(duration),fg,21,6,mono,1)
    end
    if at then
        local tx=left+2*half*at
        local ty=railY(at)
        vector(line(tx,ty-31,tx,ty+10,1.4),brass)
        if not classic then vector(disc(tx,ty,3.2),brass) end
        local cx=clamp(tx,66,W-66)
        label(cx,ty-49,human(at*duration),brass,22,5,classic and terminal or mono,1.1,bg)
    end
    present(dial,concat(out,'\n'))
end

local interval,lastDraw,due=1/60,0,0
local function schedule(at)
    -- Coalesce bursts of mouse and IPC events into the next refresh.
    if timer and due<=at then return end
    if timer then timer:kill() end
    due=at
    timer=mp.add_timeout(max(0,at-clock()),draw)
end
wake=function()
    schedule(max(clock(),lastDraw+interval))
end
local function invalidate()
    if menu then menu.dirty=true end
    clearBar()
    wake()
end
-- With the audio clock mpv can present the OSD only once per film frame.
-- Ask the GPU to present repeated frames at vsync while the controls move.
-- Leave audio and interpolation alone, and give the clock back at rest.
local sync, retryAfter=nil,0
local function syncOverlay(moving,now)
    local animate=moving and not get('pause')
    if not sync then
        if not animate or now<retryAfter then return end
        local vo=get('current-vo')
        if vo~='gpu' and vo~='gpu-next' then return end
        if get('display-fps',0)<=get('container-fps',0)+1 or get('video-sync')~='audio' then return end
        if not set('video-sync','display-vdrop') then return end
        sync={drops=get('frame-drop-count',0),sample=now}
    end
    if animate then sync.release=now+.28 end
    if now-sync.sample>=.35 then
        -- Slow compositors can miss movie frames under the extra load.
        -- Keep the film running and let the next scene try again.
        local drops=get('frame-drop-count',0)
        if drops-sync.drops>=2 then
            retryAfter=now+15
            sync.release=now
        end
        sync.drops,sync.sample=drops,now
    end
    if now<sync.release then return sync.release end
    if get('video-sync')=='display-vdrop' then set('video-sync','audio') end
    sync=nil
end
local notification
draw=function()
    timer=nil
    if not screen() then return end
    local now=clock()
    lastDraw=now
    local moving,expiry
    if menu or disappearing then
        refresh(menu)
        moving=paintMenu(menu or disappearing,now)
    elseif untilBar>now then
        paintBar(now)
        moving=not get('pause')
        expiry=untilBar
    else
        present(plate)
        present(dial)
    end
    if untilMessage>now then
        if not notification or notification.message~=message then
            local width=min(W-56,64+12*#message)
            out={}
            vector(line(22,51,width+14,51,43),bg,34,2)
            vector(line(22,29,width+14,29,1.3),red)
            vector(line(22,29,22,72,2.4),hot)
            label(41,51,text(message,floor((width-18)/11.5)),fg,20,4,mono,.45)
            notification={message=message,data=concat(out,'\n')}
        end
        present(hud,notification.data)
        expiry=min(expiry or untilMessage,untilMessage)
    else
        present(hud)
    end
    local restore=syncOverlay(moving,now)
    if moving then schedule(now+interval)
    elseif expiry or restore then schedule(min(expiry or math.huge,restore or math.huge)) end
end
local function moved()
    local x,y=mouse()
    if menu then
        selectRow(menu,hover(menu))
    elseif (x-lastX)^2+(y-lastY)^2>9 or abs(y-railY((x-W/2)/(2*span())+.5))<30 then
        if lastX>=0 then untilBar=clock()+1.65;wake() end
        lastX,lastY=x,y
    end
end
local function navigate(d)
    if not menu then volume(-2*d);return end
    local m=menu
    local i=m.selected or (d>0 and 0 or #m.rows+1)
    if m.page=='main' then
        i=(i+d-1)%#m.rows+1
    else
        i=clamp(i+d,1,#m.rows)
        if i>1 and i<m.top then m.top=i end
        if i>=m.top+m.count then m.top=i-m.count+1 end
    end
    selectRow(m,i)
end

local function horizontal(d)
    if not menu then seek(5*d);return end
    local row=menu.rows[menu.selected or 0]
    if row then adjust(row.key,d) end
end
local bindings={
    SPACE=toggle,PLAYPAUSE=toggle,MBTN_LEFT=click,MBTN_RIGHT=right,MBTN_MID=mute,
    MBTN_BACK=function() seek(-10) end,MBTN_FORWARD=function() seek(10) end,
    WHEEL_UP=function() wheel(1) end,WHEEL_DOWN=function() wheel(-1) end,
    MOUSE_MOVE=moved,LEFT=function() horizontal(-1) end,RIGHT=function() horizontal(1) end,
    ENTER=function() if menu then choose(menu.rows[menu.selected or 1]) end end,
    UP=function() navigate(-1) end,DOWN=function() navigate(1) end,
    q=function() command('quit') end,ESC=function() if menu then right() else command('quit') end end,
    f=function() command('cycle','fullscreen') end,m=mute,
    a=function() changeTrack('audio',1) end,s=function() changeTrack('sub',1) end,
    c=function() adjust('compressor',1);notice('Compressor   '..c.compressor) end,
    z=function() adjust('picture',1);notice('Picture   '..c.scale) end,
    ['[']=function() adjust('subDelay',-1);notice(string.format('Subtitles   %+.2f s',c.subDelay)) end,
    [']']=function() adjust('subDelay',1);notice(string.format('Subtitles   %+.2f s',c.subDelay)) end,
    TAB=function() if menu then close() else panel('main',true) end end
}
for key,fn in pairs(bindings) do
    mp.add_forced_key_binding(key,'takt-'..key,fn,{repeatable=key=='LEFT' or key=='RIGHT' or key=='UP' or key=='DOWN'})
end
local function applyStyle(style)
    if not style then return end
    local previous=R
    classic=style.design=='classic'
    minimal=style.uiMode=='minimal'
    dpi=clamp(tonumber(style.uiScale) or 100,60,110)/100
    cfg.reduced=style.reduced
    applyInks(style.inks)
    notification,disappearing=nil,nil
    if screen() and menu then
        menu.x,menu.y=menu.x*previous/R,menu.y*previous/R
        place(menu)
        if menu.selected and menu.page~='main' then
            menu.top=clamp(menu.top,menu.selected-menu.count+1,max(2,menu.selected))
            place(menu)
        end
    end
    invalidate()
end
mp.register_script_message('takt-style',function(payload) applyStyle(utils.parse_json(payload)) end)
mp.register_script_message('takt-init',function(payload)
    local data=utils.parse_json(payload)
    if data then cfg=data;applyStyle(data.style or data);c=data.controls;c.crop=c.crop or '';store() end
end)
mp.register_script_message('takt-ready',function()
    picture();audio();subtitles()
    ready=true
end)
mp.register_script_message('takt-notice',function(msg) notice(text(msg,64)) end)
mp.register_script_message('takt-imported',function()
    c.subDelay=0;subtitles();notice('Subtitle added')
end)
mp.register_script_message('takt-crop',function(crop)
    if c.scale~='Trim' then return end
    c.crop=crop;picture()
    if crop=='' then notice('No stable bars detected') end
end)

mp.observe_property('display-fps','number',function(_,fps)
    interval=1/clamp(fps and fps>0 and fps or 60,48,120)
end)
mp.observe_property('pause','bool',function(_,v)
    if not ready then return end
    untilBar=0
    if menu then menu.still=nil;wake()
    elseif v then notice('PAUSE') else untilMessage=0;wake() end
end)
mp.observe_property('osd-dimensions','native',function()
    if screen() and menu then place(menu) end
    notification=nil
    invalidate()
end)
mp.observe_property('track-list','native',function()
    cachedTracks={}
    invalidate()
end)
for _,key in ipairs({'volume','mute','user-data/takt-controls'}) do
    mp.observe_property(key,'native',invalidate)
end
mp.register_event('shutdown',function() plate:remove();dial:remove();hud:remove() end)
