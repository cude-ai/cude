"use strict";
const $ = (s) => document.querySelector(s),
  $$ = (s) => Array.from(document.querySelectorAll(s));
let still = matchMedia("(prefers-reduced-motion: reduce)").matches,
  inView = true;
document.documentElement.classList.remove("no-js");
const app = $("#simulation"),
  sales = $("#sales");
function collapse() {
  for (const b of $$(".drop>button")) {
    b.setAttribute("aria-expanded", "false");
    b.nextElementSibling.hidden = true;
  }
}
function closeNav() {
  collapse();
  $("#navlinks").classList.remove("open");
  $("#hamb").setAttribute("aria-expanded", "false");
}
$("#hamb").onclick = () => {
  let on = $("#navlinks").classList.toggle("open");
  $("#hamb").setAttribute("aria-expanded", on);
  collapse();
  if (on) $("#navlinks button").focus();
};
$$(".drop>button").forEach(
  (b) =>
    (b.onclick = () => {
      let has = b.nextElementSibling.hidden;
      collapse();
      if (has) {
        b.setAttribute("aria-expanded", "true");
        b.nextElementSibling.hidden = false;
      }
    }),
);
document.addEventListener("click", (e) => {
  if (!e.target.closest("nav") || e.target.closest("nav a")) closeNav();
  else if (!e.target.closest(".drop")) collapse();
});
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") {
    const trigger = $(".drop>button[aria-expanded=true]");
    if (trigger) {
      collapse();
      trigger.focus();
    } else if ($("#navlinks").classList.contains("open")) {
      closeNav();
      $("#hamb").focus();
    }
  }
});
$("nav").onfocusout = (e) => {
  if (e.relatedTarget && !$("nav").contains(e.relatedTarget)) closeNav();
};

const roleButtons = $$("#roles button");
const profiles = $$(".profile");
function avatar(i) {
  return profiles[i].querySelector(".av").outerHTML;
}
function role(i) {
  roleButtons.forEach((b, j) => b.setAttribute("aria-pressed", j === i));
  profiles.forEach((panel, j) => (panel.hidden = j !== i));
  if (!still)
    profiles[i].animate(
      [
        { opacity: 0.55, transform: "translateY(4px)" },
        { opacity: 1, transform: "none" },
      ],
      { duration: 270 },
    );
}
roleButtons.forEach((button, i) => (button.onclick = () => role(i)));
role(0);
const stepButtons = $$(".step");
stepButtons.forEach(
  (button, i) =>
    (button.onclick = () => {
      stepButtons.forEach((b) => b.setAttribute("aria-expanded", b === button));
      $("#graph").dataset.mode = i;
      $("#event-title").textContent = button.dataset.title;
      $("#command").textContent = button.dataset.command;
      if (!still)
        $("#command").animate(
          [
            { opacity: 0.2, transform: "translateY(3px)" },
            { opacity: 1, transform: "none" },
          ],
          { duration: 330 },
        );
    }),
);
// The workflow is a local illustration. It never writes to a repository.
const tasks = [
  ["Define acceptance criteria", "Product Owner", 0, "Mapped new and returning users."],
  ["Plan the sign-in flow", "Architect", 1, "Designed the callback and session flow."],
  ["Build the sign-in button", "Frontend", 3, "Created the sign-in and retry states."],
  ["Handle the OAuth callback", "Backend", 4, "Connected the callback to the session store."],
  ["Test account linking", "QA Engineer", 5, "Verified returning users and cancellations."],
  ["Review the changes", "Reviewer", 6, "Checked the patch. Ready for approval."],
];
const doing = [
  "Writing acceptance criteria…",
  "Mapping the sign-in flow…",
  "Building the sign-in button…",
  "Connecting the OAuth callback…",
  "Running sign-in scenarios…",
  "Reviewing the proposed patch…",
];
let stage = still ? 2 : 0,
  run = !still,
  elapsed = 0,
  last = 0,
  visible = true;
const title = $("#typing").textContent.trim(),
  play = $("#play"),
  accept = $("#approval");
function setPlay(active) {
  run = active;
  play.innerHTML = run
    ? '<svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24"><use href="#icon-Pause"></use></svg>'
    : '<svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24"><use href="#icon-Play"></use></svg>';
  let name = run ? "Pause simulation" : stage >= 6 ? "Replay simulation" : "Play simulation";
  play.title = name;
  play.setAttribute("aria-label", name);
  app.classList.toggle("paused", !run);
}

$$(".taskrow").forEach(
  (b, i) =>
    (b.onclick = () => {
      elapsed = 0;
      setPlay(!still);
      render(i);
    }),
);
function render(i) {
  stage = i;
  const done = Math.min(i, 6);
  $$(".taskrow").forEach((b, j) => {
    const complete = j < done,
      active = j === i || (i === 2 && j === 3);
    b.className = "taskrow " + (complete ? "done" : active ? "active" : "");
    b.setAttribute("aria-pressed", active && !complete);
    b.innerHTML =
      (complete
        ? '<svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24"><use href="#icon-CircleCheck"></use></svg>'
        : active
          ? '<svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24"><use href="#icon-LoaderCircle"></use></svg>'
          : '<svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24"><use href="#icon-CircleDashed"></use></svg>') +
      tasks[j][0] +
      "<span>" +
      tasks[j][1] +
      "</span>";
  });
  $("#count").textContent = done + " of 6 complete";
  $("#fill").style.width = ((done + (i < 6 ? 0.36 : 0)) / 6) * 100 + "%";
  $("#typing").textContent = title;
  $("#typing").classList.remove("writing");
  $("#status").textContent = [
    "Planning",
    "Designing",
    "In progress",
    "In progress",
    "Testing",
    "In review",
    "Awaiting approval",
    "Merged",
  ][i];
  $("#status").style.cssText =
    i === 7 ? "background:#def7ef;color:#07745b" : i === 6 ? "background:#fff0d3;color:#8f5306" : "";
  const updates = [];
  function event(who, what, av) {
    updates.push(
      '<div class="feeditem">' +
        av +
        '<div><div class="activityname">' +
        who +
        "</div><small>" +
        what +
        "</small></div></div>",
    );
  }
  if (i === 7)
    event(
      "You",
      "Approved and merged both changes.",
      '<span class="av" style="--fg:#00745b;--bg:#dbf7ef"><svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24"><use href="#icon-GitMerge"></use></svg></span>',
    );
  if (i === 6)
    event(
      "Your turn",
      "Review complete. Approve the simulated merge.",
      '<span class="av" style="--fg:#b66b09;--bg:#fff0d5"><svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24"><use href="#icon-GitPullRequest"></use></svg></span>',
    );
  if (i === 2) event("Backend", doing[3], avatar(4));
  for (let n = Math.min(i, 5); n >= 0; n--)
    event(tasks[n][1], i === n ? doing[n] : tasks[n][3], avatar(tasks[n][2]));
  event(
    "You",
    "Requested Google authentication.",
    '<span class="av" style="--fg:#566383;--bg:#e9ecf6"><svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24"><use href="#icon-User"></use></svg></span>',
  );
  $("#events").innerHTML = updates.slice(0, 4).join("");
  if (i >= 6) setPlay(false);
  accept.disabled = i < 6;
  accept.innerHTML =
    i === 7
      ? '<svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24"><use href="#icon-RotateCcw"></use></svg> Replay workflow'
      : '<svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24"><use href="#icon-GitMerge"></use></svg> Approve &amp; merge';
  $("#hint").textContent =
    i === 7
      ? "Feature complete"
      : i === 6
        ? "Simulation only · No repository changes"
        : "Waiting for review";
  $("#pulse").style.opacity = i === 7 ? 0 : 1;
}
function restart() {
  elapsed = 0;
  setPlay(true);
  render(0);
}
$("#restart").onclick = restart;
play.onclick = () => (stage >= 6 ? restart() : setPlay(!run));
accept.onclick = () => {
  if (stage === 6) {
    render(7);
    notice("Simulation complete. Both changes merged.");
  } else if (stage === 7) restart();
};
setPlay(run);
render(stage);
function tick(dt) {
  if (!run || !visible || sales.open || document.hidden) return;
  elapsed += dt;
  if (stage === 0) {
    const letters = Math.min(title.length, Math.floor(elapsed / 43) + 1);
    $("#typing").textContent = title.slice(0, letters);
    $("#typing").classList.toggle("writing", letters < title.length);
  }
  if (elapsed > [3450, 2900, 3900, 2600, 3200, 3200][stage]) {
    elapsed = 0;
    render(stage + 1);
  }
}
$("#contact").onclick = (e) => {
  if (sales.showModal) {
    e.preventDefault();
    sales.showModal();
  }
};
$$("dialog").forEach((d) => {
  d.querySelector(".close").onclick = () => d.close();
  d.addEventListener("click", (e) => {
    if (
      e.target === d &&
      !(
        e.clientX >= d.offsetLeft &&
        e.clientX <= d.offsetLeft + d.offsetWidth &&
        e.clientY >= d.offsetTop &&
        e.clientY <= d.offsetTop + d.offsetHeight
      )
    )
      d.close();
  });
});

const tabs = $$(".cmdtabs button");
function setCommand(i) {
  tabs.forEach((b, j) => {
    b.classList.toggle("on", i === j);
    b.setAttribute("aria-pressed", i === j);
  });
  $$(".cmdrow code").forEach((c, j) => (c.hidden = i !== j));
  $$(".installnote").forEach((n, j) => (n.hidden = i !== j));
}
tabs.forEach((b, i) => (b.onclick = () => setCommand(i)));
setCommand(0);
let toastTimer;
function notice(msg) {
  let t = $("#toast");
  t.textContent = msg;
  t.classList.add("up");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => t.classList.remove("up"), 2700);
}
$("#copy").onclick = async () => {
  let text = $(".cmdrow code:not([hidden])").textContent,
    ok = false;
  try {
    await navigator.clipboard.writeText(text);
    ok = true;
  } catch {
    let range = document.createRange(),
      sel = window.getSelection();
    range.selectNodeContents($(".cmdrow code:not([hidden])"));
    sel.removeAllRanges();
    sel.addRange(range);
    try {
      ok = document.execCommand("copy");
    } catch {}
    if (ok) sel.removeAllRanges();
  }
  if (ok) {
    notice("Copied to clipboard");
    $("#copy").innerHTML =
      '<svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24"><use href="#icon-Check"></use></svg>';
    setTimeout(
      () =>
        ($("#copy").innerHTML =
          '<svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24"><use href="#icon-Copy"></use></svg>'),
      1400,
    );
  } else notice("Command selected. Use Ctrl+C or ⌘C to copy.");
};
$("#bars").innerHTML = [21, 40, 28, 58, 50, 45, 73, 54, 67, 84, 53, 70, 83, 60, 93, 76, 88, 97]
  .map((h, i) => '<span style="height:' + h + "%;animation-delay:-" + i * 0.45 + 's"></span>')
  .join("");
if ("IntersectionObserver" in window) {
  const io = new IntersectionObserver(
    (entries) =>
      entries.forEach((e) => {
        if (e.isIntersecting) {
          e.target.classList.add("seen");
          io.unobserve(e.target);
        }
      }),
    { rootMargin: "0px 0px -24px 0px" },
  );
  $$(".providers,.space,.integrations,#install .wrap").forEach((n) => {
    n.classList.add("reveal");
    io.observe(n);
  });
  new IntersectionObserver(([e]) => (visible = e.isIntersecting)).observe(app);
  new IntersectionObserver(([e]) => (inView = e.isIntersecting)).observe($("#ribbons"));
}
function motion(value) {
  still = value;
  document.documentElement.classList.toggle("still", value);
  $("#motion").setAttribute("aria-pressed", value);
  $("#motion").innerHTML = value
    ? '<svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24"><use href="#icon-Play"></use></svg> Resume motion'
    : '<svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24"><use href="#icon-Pause"></use></svg> Pause motion';
  if (stage < 6) setPlay(!value);
  wave(phase);
}
$("#motion").onclick = () => motion(!still);
const canvas = $("#ribbons"),
  ctx = canvas.getContext("2d");
let w,
  h,
  dpr,
  phase = 0,
  painted = -100;
function size() {
  if (!ctx) return;
  w = canvas.clientWidth;
  h = canvas.clientHeight;
  dpr = Math.min(2, window.devicePixelRatio || 1);
  canvas.width = w * dpr;
  canvas.height = h * dpr;
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  wave(phase);
}
function wave(t) {
  if (!w || !ctx) return;
  ctx.clearRect(0, 0, w, h);
  const mobile = w < 700;
  const lineCount = mobile ? 42 : 77;
  for (let side = 0; side < 2; side++) {
    ctx.save();
    if (side) {
      ctx.translate(w, 0);
      ctx.scale(-1, 1);
    }
    const reach = w * (mobile ? 0.67 : 0.602),
      shift = side ? 1.8 : 0;
    const opacity = ctx.createLinearGradient(0, 0, reach, 0);
    const hue = side ? "66,78,246" : "49,97,246";
    opacity.addColorStop(0, "rgba(" + hue + ",.52)");
    opacity.addColorStop(0.24, "rgba(" + hue + ",.47)");
    opacity.addColorStop(0.62, "rgba(70,124,255,.31)");
    opacity.addColorStop(1, "rgba(143,196,255,0)");
    ctx.strokeStyle = opacity;
    function point(x, k) {
      let v = x / reach;
      const edge = (side ? 0.23 : 0.285) + 0.018 * Math.cos(t + shift);
      const slope = 0.255 * v + 0.04 * Math.cos(v * 6.6 + t * 0.55 + shift);
      const twist = 0.18 * Math.sin(v * 5.45 - 1.32 + shift * 0.18 + k * 1.98 + 0.27 * Math.sin(t + shift));
      const fold = 0.094 * Math.cos(v * 8.4 + k * 3.48 + shift * 0.19 + t * 0.44);
      let y = edge + slope + 0.18 + twist + fold + k * 0.108;
      if (mobile) y = 0.48 + (y - 0.4) * 0.7;
      return y * h;
    }
    for (let i = 0; i < lineCount; i++) {
      const k = i / (lineCount - 1);
      ctx.lineWidth = 0.7 + 0.38 * k;
      ctx.globalAlpha = 0.41 + 0.55 * Math.pow(Math.sin(k * 3.14), 2);
      ctx.beginPath();
      for (let x = -3; x <= reach + 3; x += 5) {
        const y = point(x, k);
        if (x === -3) ctx.moveTo(x, y);
        else ctx.lineTo(x, y);
      }
      ctx.stroke();
    }
    ctx.fillStyle = opacity;
    ctx.globalAlpha = 0.8;
    for (let j = 0; j < 20; j++) {
      let k = 0.12 + j / 24;
      let x = (t * 22 + j * 123.7) % reach;
      const y = point(x, k);
      ctx.beginPath();
      ctx.arc(x, y, 1.3 + (j % 3) * 0.51, 0, Math.PI * 2);
      ctx.fill();
    }
    ctx.restore();
  }
}
function frame(now) {
  const dt = last ? Math.min(90, now - last) : 0;
  last = now;
  tick(dt);
  if (inView && !still && !document.hidden && !sales.open && now - painted > 40) {
    phase += Math.min(now - painted, 75) * 0.00057;
    wave(phase);
    painted = now;
  }
  requestAnimationFrame(frame);
}
function tilt() {
  app.style.setProperty("--tilt", Math.max(0, Math.min(4, 4 - scrollY / 80)) + "deg");
}
size();
motion(still);
tilt();
window.addEventListener("resize", size, { passive: true });
window.addEventListener("scroll", tilt, { passive: true });
requestAnimationFrame(frame);

const tower = $("#tower"),
  city = $("#city");
function showCity() {
  city.hidden = false;
}
function hideCity() {
  city.hidden = true;
}
tower.addEventListener("pointerenter", (e) => {
  if (e.pointerType !== "touch") showCity();
});
tower.addEventListener("pointerleave", (e) => {
  if (e.pointerType !== "touch" && !tower.matches(":focus-visible")) hideCity();
});
tower.addEventListener("focus", showCity);
tower.addEventListener("blur", hideCity);
tower.addEventListener("click", showCity);
document.addEventListener("pointerdown", (e) => {
  if (!tower.contains(e.target)) hideCity();
});
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") hideCity();
});
