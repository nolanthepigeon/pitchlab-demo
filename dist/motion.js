"use strict";
// Each segment carries a brightness so rear rails and panel faces can recede independently.
function geometry() {
  const segments = [];
  function line(a, b, light = 0.6) {
    segments.push([a, b, light]);
  }
  function box(x, y, z, w, h, d, light) {
    const vertices = Array.from({ length: 8 }, (_, i) => [
      x + (i & 1 ? 0.5 : -0.5) * w,
      y + (i & 2 ? 0.5 : -0.5) * h,
      z + (i & 4 ? 0.5 : -0.5) * d,
    ]);
    for (let i = 0; i < 8; i++)
      for (const axis of [1, 2, 4])
        if (!(i & axis)) line(vertices[i], vertices[i | axis], light);
  }
  return { segments, line, box };
}
function rackGeometry() {
  const g = geometry();
  // The aisle recedes along z. Fronts face the camera across the aisle.
  for (let rack = 0; rack < 32; rack++) {
    const z = rack * 1.6 - 1.7;
    const add = (x, y, d, w, h, l, light) => g.box(x, y, z + d, w, h, l, light);
    add(0, 0, 0.78, 1.14, 3.96, 1.5, 0.23);
    for (const dz of [0.04, 1.52]) add(-0.61, 0, dz, 0.085, 4, 0.085, 0.78);
    for (const y of [-2, 2]) add(-0.61, y, 0.78, 0.085, 0.08, 1.58, 0.65);
    for (let tray = 0; tray < 8; tray++) {
      const y = -1.67 + tray * 0.451;
      add(-0.56, y, 0.78, 0.14, 0.35, 1.34, 0.49);
      for (const offset of [0.28, 1.02])
        add(-0.65, y - 0.07, offset, 0.05, 0.07, 0.23, 0.6);
      for (let cable = 0; cable < 3; cable++) {
        let prev;
        for (let j = 0; j <= 7; j++) {
          const t = j / 7,
            p = [
              -0.67 - 0.055 * Math.sin(Math.PI * t),
              y + cable * 0.061 - 0.08 * Math.sin(Math.PI * t),
              z + 0.15 + 1.24 * t,
            ];
          if (prev) g.line(prev, p, 0.51);
          prev = p;
        }
      }
      for (let port = 0; port < 9; port++)
        g.line(
          [-0.65, y + 0.09, z + 0.2 + port * 0.14],
          [-0.65, y + 0.09, z + 0.25 + port * 0.14],
          0.34,
        );
    }
    // Floor and ceiling seams continue through the vanishing point.
    for (const y of [-2.08, 2.08]) g.line([-4.2, y, z], [-0.66, y, z], 0.12);
  }
  return g.segments;
}
function campusGeometry() {
  const g = geometry();
  g.box(0, -0.42, 0, 9, 0.18, 6, 0.55);
  for (let row = 0; row < 2; row++)
    for (let col = 0; col < 3; col++) {
      const x = (col - 1) * 2.65,
        z = (row - 0.5) * 2.3;
      g.box(x, 0.06, z, 2.24, 0.95, 1.6, 0.85);
      g.box(x, 0.56, z, 2.3, 0.08, 1.67, 0.62);
      for (let n = -1; n <= 1; n++) {
        g.box(x + n * 0.64, 0.69, z, 0.52, 0.2, 0.92, 0.65);
        for (let m of [-0.22, 0.22]) {
          let prev;
          for (let j = 0; j <= 16; j++) {
            const a = (j * Math.PI) / 8,
              p = [
                x + n * 0.64 + 0.18 * Math.cos(a),
                0.8,
                z + m + 0.18 * Math.sin(a),
              ];
            if (prev) g.line(prev, p, 0.48);
            prev = p;
          }
        }
      }
      for (let slot = -3; slot <= 3; slot++)
        g.line(
          [x + slot * 0.26, -0.35, z + 0.802],
          [x + slot * 0.26, 0.38, z + 0.802],
          0.37,
        );
      g.box(x + 0.65, -0.18, z + 0.83, 0.32, 0.47, 0.045, 0.55);
    }
  for (let side of [-1, 1])
    for (let i = 0; i < 4; i++)
      g.box(side * 4.05, -0.17, -1.9 + i * 1.12, 0.36, 0.42, 0.57, 0.49);
  // Three coloured input traces converge at the central rack.
  for (let channel = 0; channel < 3; channel++) {
    const start = [-4.8 + channel * 3.3, 0.03, 3.9];
    const bend = [start[0], 0.03, 3.18 - channel * 0.18];
    const join = [0.35, 0.03, bend[2]];
    g.line(start, bend, 2);
    g.line(bend, join, 2);
    g.line(join, [0.35, 0.85, 1.22], 2);
  }
  return g.segments;
}
const vertex = `
attribute vec4 rack,campus;
uniform vec2 viewport;
uniform float travel,clock;
varying float glow;
varying float signalBlue;
vec2 turn(vec2 p,float a){return vec2(p.x*cos(a)-p.y*sin(a),p.x*sin(a)+p.y*cos(a));}
void main(){
 float p=travel, ab=smoothstep(.245,.37,p);
 float aspect=viewport.x/viewport.y;
 vec3 r=rack.xyz;
 float slide=.45*sin(clock*.14)+p*2.;
 float depth=max(.14,r.z+3.2-slide);
 vec2 corridor=vec2(-.54+(r.x+1.54)*1.93/depth/aspect,(r.y+.20)*1.93/depth);
 float ra=rack.w*.78/(1.+depth*.18)*smoothstep(.12,1.1,depth);
 vec3 c=campus.xyz;c.xz=turn(c.xz,-.41-.26*p-.035*sin(clock*.17));
 c.yz=turn(c.yz,.53);float cf=2.0/max(5.,11.-c.z);
 vec2 site=c.xy*cf*(.83+smoothstep(.08,.33,p)*.35)*min(1.,aspect)/vec2(aspect,1.);
 vec2 pos=mix(site,corridor,ab);
 float trace=step(1.5,campus.w);
 float pulse=.45+.55*pow(.5+.5*cos((campus.x+campus.z)*3.-clock*3.),3.);
 float ca=mix(campus.w*.69,pulse,trace);
 float dim=1.-.7*4.*ab*(1.-ab);
 glow=mix(ca,ra,ab)*dim;
 signalBlue=trace*(1.-ab);
 gl_Position=vec4(pos,0.,1.);
}`;
function drawEngine(canvas) {
  const gl = canvas.getContext("webgl", {
    alpha: false,
    antialias: true,
    powerPreference: "low-power",
  });
  if (!gl) return null;
  const program = gl.createProgram();
  for (const [type, source] of [
    [gl.VERTEX_SHADER, vertex],
    [
      gl.FRAGMENT_SHADER,
      "precision mediump float; varying float glow; varying float signalBlue; void main(){gl_FragColor=vec4(mix(vec3(.82,.87,.89),vec3(.19,.60,1.),signalBlue),glow);}",
    ],
  ]) {
    const sh = gl.createShader(type);
    gl.shaderSource(sh, source);
    gl.compileShader(sh);
    if (!gl.getShaderParameter(sh, gl.COMPILE_STATUS))
      throw Error(gl.getShaderInfoLog(sh));
    gl.attachShader(program, sh);
    gl.deleteShader(sh);
  }
  gl.linkProgram(program);
  if (!gl.getProgramParameter(program, gl.LINK_STATUS))
    throw Error(gl.getProgramInfoLog(program));
  gl.useProgram(program);
  const shapes = [rackGeometry(), campusGeometry()];
  const count = Math.max(...shapes.map((s) => s.length)),
    buffers = [];
  for (const [i, label] of ["rack", "campus"].entries()) {
    const lines = shapes[i],
      data = new Float32Array(count * 8);
    for (let j = 0; j < count; j++) {
      const [a, b, v] = lines[j % lines.length],
        weight = j < lines.length ? v : 0;
      data.set([...a, weight, ...b, weight], j * 8);
    }
    const buf = gl.createBuffer();
    buffers.push(buf);
    gl.bindBuffer(gl.ARRAY_BUFFER, buf);
    gl.bufferData(gl.ARRAY_BUFFER, data, gl.STATIC_DRAW);
    const loc = gl.getAttribLocation(program, label);
    gl.enableVertexAttribArray(loc);
    gl.vertexAttribPointer(loc, 4, gl.FLOAT, false, 0, 0);
  }
  const uniforms = Object.fromEntries(
    ["viewport", "clock", "travel"].map((k) => [
      k,
      gl.getUniformLocation(program, k),
    ]),
  );
  gl.enable(gl.BLEND);
  gl.blendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA);
  gl.clearColor(0.006, 0.009, 0.01, 1);
  return {
    render(progress, time) {
      const ratio = Math.min(devicePixelRatio, 1.5),
        width = Math.max(1, Math.round(canvas.clientWidth * ratio)),
        height = Math.max(1, Math.round(canvas.clientHeight * ratio));
      if (canvas.width !== width || canvas.height !== height) {
        canvas.width = width;
        canvas.height = height;
        gl.viewport(0, 0, width, height);
      }
      gl.clear(gl.COLOR_BUFFER_BIT);
      gl.uniform2f(uniforms.viewport, width, height);
      gl.uniform1f(uniforms.travel, progress);
      gl.uniform1f(uniforms.clock, time);

      let visibleCount = count;
      if (progress <= 0.245) visibleCount = shapes[1].length;
      else if (progress >= 0.37) visibleCount = shapes[0].length;
      gl.drawArrays(gl.LINES, 0, visibleCount * 2);
    },
    dispose() {
      buffers.forEach((b) => gl.deleteBuffer(b));
      gl.deleteProgram(program);
      gl.getExtension("WEBGL_lose_context")?.loseContext();
    },
  };
}
const clamp = (v) => Math.min(1, Math.max(0, v));

const stages = [
  {
    label: "数据汇集",
    title: "把一场比赛拆成可比较的数据",
    detail: "赛程、赔率、阵容、近期状态与战术信号统一口径，形成可追溯的赛前底稿。",
    stop: 0.18,
  },
  {
    label: "多维研判",
    title: "概率、赔率与战术一起计算",
    detail: "多源数据交叉验证，衡量胜、平、负的概率区间与赔率价值，并结合两队打法判断风险所在。",
    stop: 0.615,
  },
  {
    label: "策略输出",
    title: "让研判落到虚拟资金管理",
    detail: "结合虚拟预算、目标收益与可承受回撤，把分析结论转换成建议方向和每一场的建议金额。",
    stop: 1,
  },
];
const reportHref = "#app";
function stageChart() {
  return `<div class="goal-chart"><div class="chart-key"><span>主队</span><span>客队</span><small>近六场常规时间进球</small></div><div class="goal-rounds">${rounds
    .map(
      (r, i) =>
        `<div class="goal-round"><div class="pair">${["ES", "EN"]
          .map((t) => {
            let v = form[t][i][0];
            return `<i style="--goals:${v}"><b>${v}</b></i>`;
          })
          .join("")}</div><small>第 ${i + 1} 场</small></div>`,
    )
    .join("")}</div></div>`;
}
class MatchSequence extends HTMLElement {
  connectedCallback() {
    this.innerHTML = `<div class="seq-sticky"><div class="seq-copy"><small class="seq-kicker">AI 量化研判</small><h2></h2><p class="seq-description"></p>
 <div class="seq-tabs" aria-label="分析阶段">${stages.map((s) => `<div class="seq-item"><button>${s.label}</button></div>`).join("")}</div><a class="btn outline seq-link" href="${reportHref}">查看完整报告</a></div>
 <div class="seq-view"><canvas aria-hidden="true"></canvas>
 <div class="input-list" aria-hidden="true"><span>赛程</span><span>常规时间比分</span><span>战术观察</span></div>${stageChart()}<video class="shot-canvas" muted playsinline preload="auto" poster="strike-poster.webp" aria-label="球员射门与虚拟资金策略演示"><source src="strike-shot.mp4" type="video/mp4"></video><div class="shot-panel" aria-hidden="true"></div><a class="shot-link" href="${reportHref}" aria-label="查看完整报告" hidden></a><button class="shot-control" type="button" hidden></button>
 <p class="scene-caption"></p></div></div>`;
    const find = (s) => this.querySelector(s),
      pin = this.firstElementChild,
      view = find(".seq-view"),
      canvas = find("canvas"),
      title = find("h2"),
      description = find(".seq-description"),
      caption = find(".scene-caption"),
      shotLink = find(".shot-link"),
      shotControl = find(".shot-control"),
      shotPanel = find(".shot-panel"),
      shotVideo = find(".shot-canvas");
    const tabs = [...this.querySelectorAll(".seq-item")],
      columns = [...this.querySelectorAll(".goal-round")],
      inputTags = [...this.querySelectorAll(".input-list span")];
    const still = matchMedia(
      "(prefers-reduced-motion:reduce), (max-height:570px)",
    );
    const controller = new AbortController(),
      opts = { signal: controller.signal };
    const total = (t) => form[t].slice(0, 6).reduce((s, m) => s + m[0], 0);
    const captions = [
      "",
      "",
      "近六场合计 · 主队 " + total("ES") + " 球 / 客队 " + total("EN") + " 球",
    ];
    const shotBeats = [
      [
        "先确定风险边界",
        "以虚拟预算、目标收益和可承受回撤为约束，确定这场比赛的参与强度。",
        [
          ["虚拟预算", "¥2,000"],
          ["回撤上限", "8%"],
          ["单场上限", "¥80"],
        ],
      ],
      [
        "让不同信号交叉校验",
        "赔率、阵容、近期表现与战术信息同步进入模型，给出胜、平、负的概率区间。",
        [
          ["主胜区间", "43–49%"],
          ["平局区间", "24–29%"],
          ["客胜区间", "25–31%"],
        ],
      ],
      [
        "把概率优势换成仓位",
        "综合概率差、赔率与资金曲线，计算建议方向和每一场的投入金额。",
        [
          ["建议方向", "主胜"],
          ["建议金额", "¥40"],
          ["净资产占比", "2.0%"],
        ],
      ],
      [
        "下一次策略按结果重算",
        "赛果进入虚拟账本后，余额、风险敞口与目标收益共同决定下一轮策略。",
        [
          ["虚拟余额", "¥2,018"],
          ["风险敞口", "更新"],
          ["下一轮预算", "重算"],
        ],
      ],
    ];
    const reduced = matchMedia("(prefers-reduced-motion: reduce)");
    const shotDuration = () =>
      Number.isFinite(shotVideo.duration) && shotVideo.duration > 0
        ? shotVideo.duration
        : 5.6;
    let shotTime = 0,
      playing = false,
      shotBeat = -1;
    function controls(label, glyph) {
      shotControl.title = label;
      shotControl.setAttribute("aria-label", label);
      shotControl.textContent = glyph;
    }
    function showShot() {
      const duration = shotDuration(),
        t = clamp(shotTime / duration),
        next = t < 0.24 ? 0 : t < 0.56 ? 1 : t < 0.8 ? 2 : 3,
        finished = shotTime >= duration - 0.06;
      if (next !== shotBeat) {
        shotBeat = next;
        title.textContent = shotBeats[next][0];
        description.textContent = shotBeats[next][1];
        shotPanel.innerHTML = shotBeats[next][2]
          .map(([label, value]) => `<div><span>${label}</span><b>${value}</b></div>`)
          .join("");
      }
      shotControl.hidden = false;
      shotLink.hidden = playing || !finished;
      controls(
        playing
          ? "暂停策略推演"
          : finished
            ? "重新播放策略推演"
            : "播放策略推演",
        playing ? "Ⅱ" : finished ? "↻" : "▶",
      );
    }
    function seekShot(time) {
      shotTime = clamp(time / shotDuration()) * shotDuration();
      shotVideo.currentTime = shotTime;
    }
    function setShotPlaying(next) {
      playing = next;
      if (next) {
        if (shotVideo.ended || shotTime >= shotDuration() - 0.06) seekShot(0);
        shotVideo.play().catch(() => {
          playing = false;
          schedule();
        });
      } else {
        shotVideo.pause();
      }
      last = 0;
      schedule();
    }
    let engine,
      attempted = false,
      visible = false,
      frame = 0,
      last = 0,
      time = 0,
      target = 0,
      progress = 0,
      stage = -1,
      beat = -1,
      selected = 0,
      roundCount = -1,
      inputCount = -1;
    function schedule() {
      if (!frame && visible && !document.hidden)
        frame = requestAnimationFrame(draw);
    }
    function present(p) {
      const next = p < 0.32 ? 0 : p < 0.675 ? 1 : 2;
      const step = next === 0 ? 0 : p < 0.578 ? 1 : 2;
      if (stage !== next) {
        stage = next;
        if (next === 2) {
          shotBeat = -1;
          shotTime = 0;
          shotVideo.currentTime = 0;
          setShotPlaying(!reduced.matches);
          if (reduced.matches) seekShot(shotDuration() * 0.82);
        } else {
          playing = false;
          shotVideo.pause();
          shotTime = 0;
          shotControl.hidden = true;
          shotLink.hidden = true;
        }
        selected = next;
        view.dataset.index = next;
        title.textContent = stages[next].title;
        description.textContent = stages[next].detail;
        tabs.forEach((tab, i) => {
          tab.toggleAttribute("data-active", i === next);
          tab.firstElementChild.setAttribute(
            "aria-pressed",
            String(i === next),
          );
        });
        if (!still.matches)
          title.animate(
            [
              { opacity: 0.2, transform: "translateY(12px)" },
              { opacity: 1, transform: "none" },
            ],
            { duration: 260 },
          );
      }
      if (next === 2) {
        caption.textContent = "";
        showShot();
      } else if (step !== beat || !caption.textContent) {
        beat = step;
        caption.textContent = captions[step];
        description.textContent = stages[next].detail;
      }
      const filled = clamp((p - 0.38) / 0.185) * 6;
      if (filled !== roundCount) {
        roundCount = filled;
        columns.forEach((c, i) =>
          c.style.setProperty("--fill", clamp(filled - i).toFixed(3)),
        );
      }
      const inputs = still.matches ? 3 : Math.min(3, 1 + Math.floor(p / 0.064));
      if (inputs !== inputCount) {
        inputCount = inputs;
        inputTags.forEach((tag, i) =>
          tag.toggleAttribute("data-ready", i < inputs),
        );
      }
      pin.style.setProperty(
        "--part",
        clamp(
          (p - [0, 0.32, 0.675][next]) / [0.32, 0.355, 0.325][next],
        ).toFixed(3),
      );
      view.style.setProperty("--shot-in", clamp((p - 0.625) / 0.05).toFixed(3));
    }
    function draw(now) {
      frame = 0;
      if (!visible || document.hidden) return;
      if (!attempted) {
        attempted = true;
        try {
          engine = drawEngine(canvas);
        } catch (e) {
          console.warn(e);
        }
        if (!engine) view.classList.add("no-gl");
      }
      const dt = last ? Math.min(0.22, (now - last) / 1000) : 0;
      last = now;
      progress = target;
      if (!still.matches) time += dt;
      if (target < 0.675) engine?.render(progress, time);
      if (playing && stage === 2) {
        shotTime = shotVideo.ended ? shotDuration() : shotVideo.currentTime;
        if (shotVideo.ended) playing = false;
      }
      present(progress);
      if ((engine && !still.matches && target < 0.675) || playing) schedule();
    }
    const measure = () => {
      const length = this.offsetHeight - pin.offsetHeight;
      target = still.matches
        ? stages[selected].stop
        : clamp(
            (parseFloat(getComputedStyle(pin).top) -
              this.getBoundingClientRect().top) /
              Math.max(1, length),
          );
      schedule();
    };
    tabs.forEach((tab, i) =>
      tab.firstElementChild.addEventListener(
        "click",
        () => {
          if (still.matches) {
            selected = i;
            measure();
          } else {
            const start =
              scrollY +
              this.getBoundingClientRect().top -
              parseFloat(getComputedStyle(pin).top);
            window.scrollTo({
              top:
                start + (this.offsetHeight - pin.offsetHeight) * stages[i].stop,
              behavior: "instant",
            });
          }
        },
        opts,
      ),
    );
    shotControl.addEventListener(
      "click",
      () => {
        setShotPlaying(!playing);
      },
      opts,
    );
    shotVideo.addEventListener(
      "loadedmetadata",
      () => {
        if (stage === 2 && reduced.matches) seekShot(shotDuration() * 0.82);
        schedule();
      },
      opts,
    );
    shotVideo.addEventListener(
      "ended",
      () => {
        playing = false;
        shotTime = shotDuration();
        present(progress);
      },
      opts,
    );
    reduced.addEventListener(
      "change",
      () => {
        if (stage === 2 && reduced.matches) {
          setShotPlaying(false);
          seekShot(shotDuration() * 0.82);
          present(progress);
        }
      },
      opts,
    );
    const observer = new IntersectionObserver(([entry]) => {
      visible = entry.isIntersecting;
      if (visible) {
        measure();
        progress = target;
        last = 0;
        if (stage === 2 && playing)
          shotVideo.play().catch(() => {});
      } else {
        cancelAnimationFrame(frame);
        frame = 0;
        shotVideo.pause();
      }
    });
    observer.observe(this);
    window.addEventListener(
      "scroll",
      () => {
        if (visible) measure();
      },
      { ...opts, passive: true },
    );
    window.addEventListener("resize", measure, opts);
    still.addEventListener("change", measure, opts);
    document.addEventListener(
      "visibilitychange",
      () => {
        if (document.hidden) shotVideo.pause();
        else if (stage === 2 && playing)
          shotVideo.play().catch(() => {});
        last = 0;
        schedule();
      },
      opts,
    );
    present(0);
    this.cleanup = () => {
      controller.abort();
      observer.disconnect();
      cancelAnimationFrame(frame);
      engine?.dispose();
    };
  }
  disconnectedCallback() {
    this.cleanup?.();
  }
}

class MatchFilm extends HTMLElement {
  connectedCallback() {
    const video = this.querySelector("video"),
      control = this.parentNode.querySelector(".film-control"),
      reduced = matchMedia("(prefers-reduced-motion:reduce)");
    const abort = new AbortController(),
      opts = { signal: abort.signal };
    let manual,
      visible = false;
    const update = () => {
      const wanted = manual ?? !reduced.matches;
      if (wanted && visible && !document.hidden) {
        if (!video.getAttribute("src")) video.src = "matchday.mp4";
        video.play().catch(() => {});
      } else video.pause();
    };
    const label = () => {
      const playing = !video.paused;
      control.textContent = playing ? "Ⅱ" : "▶";
      control.title = playing ? "暂停首屏视频" : "播放首屏视频";
      control.setAttribute("aria-label", control.title);
    };
    control.addEventListener(
      "click",
      () => {
        manual = video.paused;
        update();
      },
      opts,
    );
    video.addEventListener("play", label, opts);
    video.addEventListener("pause", label, opts);
    const observer = new IntersectionObserver(([e]) => {
      visible = e.isIntersecting;
      update();
    });
    observer.observe(this);
    document.addEventListener("visibilitychange", update, opts);
    reduced.addEventListener(
      "change",
      () => {
        manual = undefined;
        update();
      },
      opts,
    );
    label();
    this.cleanup = () => {
      abort.abort();
      observer.disconnect();
      video.pause();
      video.removeAttribute("src");
      video.load();
    };
  }
  disconnectedCallback() {
    this.cleanup?.();
  }
}
customElements.define("match-film", MatchFilm);
customElements.define("match-sequence", MatchSequence);
