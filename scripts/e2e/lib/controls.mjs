// Records which declared page controls the suite really used, so a button or
// field added without a browser test fails the run instead of going unnoticed.

import { readdir, readFile } from "node:fs/promises";
import { join } from "node:path";

const PAGES = {
  "index.html": "/",
  "knowledge.html": "/knowledge",
  "report.html": "/report",
  "todos.html": "/report/todos",
};

const normalize = (text) => text.split(/\s+/).filter(Boolean).join(" ");

// watch runs in the page. It listens in the capture phase and reports every
// handler or x-model attribute an event passes on its way to the target.
function watch() {
  const keys = { tab: "Tab", enter: "Enter" };
  const handles = (name, event) => {
    if (name.startsWith("x-model"))
      return event.type === "input" || event.type === "change";
    const [type, ...modifiers] = name.slice(1).split(".");
    return (
      name.startsWith("@") &&
      type === event.type &&
      modifiers.every((m) => !keys[m] || keys[m] === event.key)
    );
  };
  for (const type of ["click", "change", "input", "keydown"]) {
    window.addEventListener(
      type,
      (event) => {
        for (
          let el = event.target;
          el?.getAttributeNames;
          el = el.parentElement
        )
          for (const name of el.getAttributeNames())
            if (handles(name, event))
              window.kbmControlUsed(
                JSON.stringify([
                  location.pathname,
                  name,
                  el.getAttribute(name),
                ]),
              );
      },
      true,
    );
  }
}

export async function recordControls(page) {
  const used = new Set();
  page.client.on("Runtime.bindingCalled", (params) => {
    if (params.name !== "kbmControlUsed") return;
    const [path, name, expression] = JSON.parse(params.payload);
    const control = `${name}="${normalize(expression)}"`;
    used.add(`${path} ${control}`).add(control);
  });
  await page.client.send("Runtime.addBinding", { name: "kbmControlUsed" });
  await page.client.send("Page.addScriptToEvaluateOnNewDocument", {
    source: `(${watch})()`,
  });
  return used;
}

// unusedControls lists the controls in the page sources that were never used.
// A page's own control must be used on that page; one in a shared partial on
// any page. Window and outside handlers have no element an event passes, so
// the scenarios assert those directly.
export async function unusedControls(staticDir, used) {
  const partials = await readdir(join(staticDir, "partials"));
  const files = [
    ...Object.keys(PAGES),
    ...partials.map((name) => `partials/${name}`),
  ];
  const unused = [];
  for (const file of files) {
    const source = await readFile(join(staticDir, file), "utf8");
    for (const [, name, expression] of source.matchAll(
      /\s((?:@(?:click|change|input|keydown)|x-model)[\w.:-]*)="([^"]*)"/g,
    )) {
      if (/\.(window|outside)\b/.test(name)) continue;
      const control = `${name}="${normalize(expression)}"`;
      const key = PAGES[file] ? `${PAGES[file]} ${control}` : control;
      if (!used.has(key)) unused.push(`${file}: ${control}`);
    }
  }
  return unused;
}
