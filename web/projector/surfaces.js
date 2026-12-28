// Lay illuminated surfaces directly on the glass. In Firefox, copying even
// an unchanged canvas back and forth for each instrument can stall a frame.
// Keep the original painted plate for the fallback and upload it only once.
const openMask = [0, 0, 1, 1];
function impression(pic, x, y, w, h, mask = openMask, beam = null, phase) {
  if (!render?.surfaces || copyingExposure) {
    if (phase === undefined) {
      pen.drawImage(pic, x, y, w, h);
      return;
    }
    const [sx, sy, a] = contactPulse(phase);
    pen.save();
    pen.globalAlpha *= a;
    pen.drawImage(pic, x + (w * (1 - sx)) / 2, y + (h * (1 - sy)) / 2, w * sx, h * sy);
    pen.restore();
    return;
  }
  if (pen.globalAlpha < 0.002) return;
  const { a, b, c, d, e, f } = pen.getTransform();
  render.surfaces.push({
    pic,
    mask,
    beam,
    phase,
    x: a * x + c * y + e,
    y: b * x + d * y + f,
    xx: a * w,
    xy: b * w,
    yx: c * h,
    yy: d * h,
    opacity: pen.globalAlpha
  });
}
function glassSurfaces(gl, render) {
  const pr = gl.createProgram();
  function add(kind, code) {
    const sh = gl.createShader(kind);
    gl.shaderSource(sh, code);
    gl.compileShader(sh);
    if (!gl.getShaderParameter(sh, gl.COMPILE_STATUS)) throw Error(gl.getShaderInfoLog(sh));
    gl.attachShader(pr, sh);
    gl.deleteShader(sh);
  }
  add(
    gl.VERTEX_SHADER,
    `#version 300 es
    uniform mat2 axes;
    uniform vec2 at, resolution;
    uniform vec4 mask;
    out vec2 uv;
    void main(){
      vec2 corner=vec2(float(gl_VertexID%2),float(gl_VertexID/2));
      uv=mix(mask.xy,mask.zw,corner);
      gl_Position=vec4((at+axes*uv)/resolution*vec2(2.,-2.)+vec2(-1.,1.),0.,1.);
    }`
  );
  add(
    gl.FRAGMENT_SHADER,
    `#version 300 es
    precision highp float;
    uniform sampler2D decal;
    uniform mat3 tint;
    uniform vec3 bias;
    uniform float opacity;
    uniform vec2 beam;
    in vec2 uv;
    out vec4 color;
    void main(){
      vec4 c=texture(decal,uv);
      if(beam.y>0.){
        float x= (uv.x-.5)*448.-beam.x+36.*(uv.y-.5);
        float light=exp(-abs(x)*.06)*.23+exp(-abs(x)*.016)*.06;
        c.rgb+=c.a*vec3(1.,.72,.54)*light*beam.y;
      }
      color=vec4(c.rgb*tint+c.a*bias,c.a)*opacity;
    }`
  );
  gl.linkProgram(pr);
  if (!gl.getProgramParameter(pr, gl.LINK_STATUS)) throw Error(gl.getProgramInfoLog(pr));
  gl.useProgram(pr);
  const u = {};
  for (const name of [
    'tint',
    'bias',
    'decal',
    'resolution',
    'at',
    'axes',
    'opacity',
    'mask',
    'beam'
  ])
    u[name] = gl.getUniformLocation(pr, name);
  gl.uniform1i(u.decal, 1);
  const textures = new Map();
  const surfaces = (render.surfaces = []);
  render.compose = () => {
    // Keep an unchanged tinted inscription on the GPU between beats. A
    // full-window SVG colour filter forced Firefox to copy every frame.
    if (!surfaces.length && !option.colour) return;
    gl.useProgram(pr);
    gl.uniformMatrix3fv(u.tint, false, tints[option.colour]);
    gl.uniform3fv(u.bias, stocks[option.colour].bias);
    gl.activeTexture(gl.TEXTURE1);
    gl.enable(gl.BLEND);
    gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
    gl.uniform2f(u.resolution, canvas.width, canvas.height);
    const count = surfaces.length + Number(!!option.colour);
    for (let i = 0; i < count; i++) {
      const s = surfaces[i] || {
        pic: ink,
        mask: openMask,
        opacity: 1,
        x: 0,
        y: 0,
        xx: ink.width,
        yy: ink.height,
        xy: 0,
        yx: 0
      };
      let tex = textures.get(s.pic);
      if (!tex) {
        if (textures.size > 54) {
          const first = textures.keys().next().value;
          gl.deleteTexture(textures.get(first));
          textures.delete(first);
        }
        tex = gl.createTexture();
        textures.set(s.pic, tex);
        gl.bindTexture(gl.TEXTURE_2D, tex);
        gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true);
        gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, s.pic);
        for (const v of [gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T])
          gl.texParameteri(gl.TEXTURE_2D, v, gl.CLAMP_TO_EDGE);
        gl.texParameteri(
          gl.TEXTURE_2D,
          gl.TEXTURE_MIN_FILTER,
          s.pic === ink ? gl.LINEAR : gl.LINEAR_MIPMAP_LINEAR
        );
        if (s.pic !== ink) gl.generateMipmap(gl.TEXTURE_2D);
      } else {
        gl.bindTexture(gl.TEXTURE_2D, tex);
        if (s.pic === ink && render.newInk)
          gl.texSubImage2D(gl.TEXTURE_2D, 0, 0, 0, gl.RGBA, gl.UNSIGNED_BYTE, ink);
      }
      // At rest only the exposed filaments change. Preserve the cached
      // lettering and vary the scale about each contact's own centre.
      let { x, y, xx, xy, yx, yy, opacity } = s;
      if (s.phase !== undefined) {
        const [sx, sy, a] = contactPulse(s.phase);
        x += 0.5 * ((1 - sx) * xx + (1 - sy) * yx);
        y += 0.5 * ((1 - sx) * xy + (1 - sy) * yy);
        xx *= sx;
        xy *= sx;
        yx *= sy;
        yy *= sy;
        opacity *= a;
      }
      gl.uniform2f(u.at, x, y);
      gl.uniformMatrix2fv(u.axes, false, [xx, xy, yx, yy]);
      gl.uniform4fv(u.mask, s.mask);
      gl.uniform2f(u.beam, s.beam?.[0] || 0, s.beam?.[1] || 0);
      gl.uniform1f(u.opacity, opacity);
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
    }
    render.newInk = false;
    gl.disable(gl.BLEND);
    gl.activeTexture(gl.TEXTURE0);
  };
  render.clear = () => {
    for (const tex of textures.values()) gl.deleteTexture(tex);
    textures.clear();
    surfaces.length = 0;
  };
  return render;
}
