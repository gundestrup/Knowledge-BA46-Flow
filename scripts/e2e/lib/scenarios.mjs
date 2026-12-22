// Browser scenarios for controls that need more than a single click. Each one
// takes the suite's context and leaves the page as it found it, unless its
// comment says otherwise.

import { appendFile, readFile } from "node:fs/promises";
import { join } from "node:path";
import { CLOUD_MODEL, EMBED_MODEL, startFakeOllama } from "./fake-ollama.mjs";

const cards = `document.querySelectorAll(".suggestion-card").length`;
const modal = `Boolean(document.querySelector(".modal.is-active"))`;
const visible = (selector) =>
  `[...document.querySelectorAll(${JSON.stringify(selector)})].filter((el) => el.offsetParent !== null)`;
const component = `Alpine.$data(document.body)`;

// clickButton clicks the visible, enabled button with exactly this label.
async function clickButton(page, label, within = "body") {
  const button = `${visible(`${within} button`)}.find(
    (el) => el.textContent.trim() === ${JSON.stringify(label)} && !el.disabled)`;
  await page.waitFor(button.concat(" !== undefined"), 10000, `button ${label}`);
  await page.eval(`${button}.click()`);
}

async function pressKey(page, key, modifiers = 0) {
  const code = { Tab: 9, Enter: 13, Escape: 27 }[key];
  const event = { key, code: key, windowsVirtualKeyCode: code, modifiers };
  if (key === "Enter") event.text = "\r";
  await page.client.send("Input.dispatchKeyEvent", {
    type: "keyDown",
    ...event,
  });
  await page.client.send("Input.dispatchKeyEvent", { type: "keyUp", ...event });
}

// A scripted click does not focus the button as a real one does, and the
// dialog returns the focus to whatever had it.
const openReject = async (page, index = 0) => {
  await page.eval(`(() => {
    const card = document.querySelectorAll(".suggestion-card")[${index}];
    const button = card.querySelector("button.is-danger");
    button.focus();
    button.click();
  })()`);
  await page.waitFor(modal, 5000, "reject dialog opens");
};

// dialogs covers every way out of the shared dialog that must not act, and
// keyboard focus staying inside it. Needs a pending suggestion.
export async function dialogs({ page, check }) {
  const before = await page.eval(cards);
  page.requests = [];
  const exits = {
    "Cancel button": () => clickButton(page, "Cancel", ".modal"),
    "close button": () =>
      page.eval(`document.querySelector(".modal .delete").click()`),
    backdrop: () =>
      page.eval(`document.querySelector(".modal-background").click()`),
    "Escape key": () => pressKey(page, "Escape"),
  };
  for (const [name, leave] of Object.entries(exits)) {
    await openReject(page);
    await leave();
    await page.waitFor(`!${modal}`, 5000, `${name} closes the dialog`);
    check(
      `dialog ${name} rejects nothing`,
      !page.requestMade("POST", "/decide") &&
        (await page.eval(cards)) === before,
      page.requestSummary(),
    );
  }

  await openReject(page);
  await page.waitFor(
    `document.activeElement?.matches(".modal input")`,
    5000,
    "dialog takes the focus",
  );
  const focused = `document.activeElement?.closest(".modal-card")
    ? document.activeElement.className : "outside"`;
  await page.eval(`document.querySelector(".modal .delete").focus()`);
  await pressKey(page, "Tab", 8);
  const last = await page.eval(
    `document.activeElement === [...document.querySelectorAll(".modal-card button")].at(-1)`,
  );
  await pressKey(page, "Tab");
  check(
    "Tab wraps inside the dialog in both directions",
    last && (await page.eval(focused)) === "delete",
    await page.eval(focused),
  );
  await pressKey(page, "Escape");
  await page.waitFor(`!${modal}`, 5000);
}

// rejectWithNote rejects the card at index and stores the typed reason.
export async function rejectWithNote({ page, check }, index, note) {
  page.requests = [];
  await openReject(page, index);
  await page.waitFor(
    `document.activeElement?.matches(".modal input")`,
    5000,
    "reject dialog opens",
  );
  await page.client.send("Input.insertText", { text: note });
  await pressKey(page, "Enter");
  await page.waitFor(`!${modal}`, 5000, "Enter confirms the dialog");
  check(
    "reject sends the typed reason",
    page.requestBody("/decide").includes(note),
    page.requestBody("/decide"),
  );
}

// withdraw takes an accepted suggestion back to pending. Needs exactly one
// accepted suggestion and leaves none.
export async function withdraw({ page, check }) {
  await page.selectValue(`select[x-model="statusFilter"]`, "accepted");
  await page.waitFor(`${cards} === 1`, 5000, "accepted card listed");
  page.requests = [];
  await clickButton(page, "Withdraw acceptance");
  await page.waitFor(`${cards} === 0`, 5000, "withdrawn card leaves the list");
  check(
    "withdraw returns the suggestion to pending",
    page.requestBody("/decide").includes('"status":"pending"'),
    page.requestBody("/decide"),
  );
  await page.selectValue(`select[x-model="statusFilter"]`, "pending");
}

// typeFilter expects the seeded set: one body change and two file moves.
export async function typeFilter({ page, check }) {
  const counts = {};
  for (const type of ["file", "body", "all"]) {
    await page.selectValue(`select[x-model="typeFilter"]`, type);
    counts[type] = await page.eval(
      `new Promise((resolve) => setTimeout(() => resolve(${cards}), 150))`,
    );
  }
  check(
    "change-type filter selects matching notes",
    counts.file === 2 && counts.body === 1 && counts.all === 3,
    JSON.stringify(counts),
  );
}

// proposalViews needs an open proposal with a diff.
export async function proposalViews({ page, check }) {
  const shown = async () => ({
    diff: await page.eval(`${visible(".proposal-diff")}.length`),
    full: await page.eval(`${visible(".proposal-content")}.length`),
    added: await page.eval(`${visible(".proposal-diff .dl-add")}.length`),
  });
  await page.waitFor(`${visible(".proposal-diff")}.length === 1`, 5000);
  const diff = await shown();
  await clickButton(page, "Full text", ".suggestion-card");
  await page.waitFor(`${visible(".proposal-content")}.length === 1`, 5000);
  const full = await shown();
  await clickButton(page, "Diff", ".suggestion-card");
  await page.waitFor(`${visible(".proposal-diff")}.length === 1`, 5000);
  const again = await shown();
  check(
    "proposal switches between diff and full text",
    diff.diff === 1 &&
      diff.full === 0 &&
      diff.added > 0 &&
      full.diff === 0 &&
      full.full === 1 &&
      again.full === 0,
    JSON.stringify({ diff, full, again }),
  );
}

// helpButtons opens and closes each explanation; usage.md must supply its text.
export async function helpButtons({ page, check }) {
  const empty = [];
  const count = await page.eval(
    `document.querySelectorAll(".kbm-help-btn").length`,
  );
  const open = visible(".kbm-help-card");
  for (let i = 0; i < count; i++) {
    const click = `document.querySelectorAll(".kbm-help-btn")[${i}].click()`;
    await page.eval(click);
    await page.waitFor(`${open}.length === 1`, 5000, `help ${i} opens`);
    if ((await page.eval(`${open}[0].textContent.trim().length`)) < 10)
      empty.push(i);
    await page.eval(click);
    await page.waitFor(`${open}.length === 0`, 5000, `help ${i} closes`);
  }
  check(
    "every help button shows its explanation",
    count >= 5 && empty.length === 0,
    `${count} buttons, empty: ${empty}`,
  );
}

export async function documentPages({ page, check }) {
  const rows = `document.querySelectorAll("table.is-hoverable tbody tr").length`;
  await page.eval(
    `(() => { ${component}.documentPageSize = 3; return ${component}.loadDocuments(); })()`,
  );
  page.requests = [];
  await clickButton(page, "Next");
  await page.waitFor(`${rows} === 1`, 5000, "second document page");
  const second = page.requestMade(
    "GET",
    "/api/documents/page?limit=3&offset=3",
  );
  await clickButton(page, "Previous");
  await page.waitFor(`${rows} === 3`, 5000, "first document page");
  check(
    "document pages load on demand",
    second && page.requestMade("GET", "/api/documents/page?limit=3&offset=0"),
    page.requestSummary(),
  );
  await page.eval(
    `(() => { ${component}.documentPageSize = 20; return ${component}.loadDocuments(); })()`,
  );
}

// reindexStatus runs against the fixture's dead MCP address.
export async function reindexStatus({ page, check }) {
  page.requests = [];
  await clickButton(page, "Refresh index status");
  await page.waitFor(
    `!${component}.reindexLoading`,
    15000,
    "index status loaded",
  );
  check(
    "unreachable MCP server is reported, not hidden",
    page.requestMade("GET", "/api/mcp/reindex-status") &&
      (await page.eval(
        `document.body.innerText.includes("Index status unavailable")`,
      )),
    page.requestSummary(),
  );
}

// reconcile edits the pending suggestion's note on disk, which makes the
// suggestion obsolete, and retires it. Leaves no pending suggestions.
export async function reconcile({ page, check, repoDir }) {
  const path = await page.eval(
    `(async () => (await (await fetch("/api/suggestions?status=pending")).json())[0].document_path)()`,
  );
  const file = join(repoDir, path);
  await appendFile(file, "\nEdited after the suggestion was made.\n");
  const edited = await readFile(file, "utf8");

  await clickButton(page, "Revalidate queue");
  const retire = "Confirm retirement of obsolete proposals";
  await clickButton(page, retire);
  await page.waitFor(modal, 5000, "retirement asks first");
  page.requests = [];
  await clickButton(page, "Cancel", ".modal");
  await page.waitFor(`!${modal}`, 5000);
  check(
    "cancelled clean-up retires nothing",
    !page.requestMade("POST", "/api/reconcile") &&
      (await page.eval(cards)) === 1,
    page.requestSummary(),
  );

  await clickButton(page, retire);
  await page.waitFor(modal, 5000, "retirement asks again");
  await page.eval(
    `document.querySelector(".modal.is-active [data-dialog-confirm]").click()`,
  );
  await page.waitFor(`${cards} === 0`, 5000, "obsolete suggestion retired");
  check(
    "clean-up retires the obsolete suggestion and leaves the note alone",
    page.requestMade("POST", "/api/reconcile") &&
      (await readFile(file, "utf8")) === edited,
    page.requestSummary(),
  );
}

// modelConsent brings Ollama up on the fixture's port with a cloud model and
// asserts that no document content reaches it before consent. Leaves the
// model choices and consent boxes cleared.
export async function modelConsent({ page, check, ollamaPort }) {
  const ollama = await startFakeOllama(ollamaPort);
  const remoteBox = `[...document.querySelectorAll("label.checkbox")].find(
    (el) => el.textContent.trim() === "Allow cloud/remote").querySelector("input")`;
  const box = (name) => `document.querySelector('input[x-model="${name}"]')`;
  const idle = `!${component}.busy`;
  try {
    await page.waitFor(idle, 30000, "idle before consent test");
    // Earlier steps ticked this one; it would count as consent.
    await page.eval(`${box("allowCloud")}.click()`);
    const panel = `document.querySelector("#generation-model").offsetParent !== null`;
    await clickButton(page, "LLM configuration");
    await page.waitFor(panel, 5000, "model panel opens");
    await clickButton(page, "Refresh from Ollama");
    await page.waitFor(
      `[...document.querySelectorAll("#generation-model option")].some(
        (el) => el.value === "${CLOUD_MODEL}" && !el.disabled)`,
      15000,
      "cloud model offered",
    );
    check(
      "remote consent is locked while every model is local",
      await page.eval(`${remoteBox}.disabled`),
    );
    await page.selectValue("#generation-model", CLOUD_MODEL);
    await page.selectValue("#embedding-model", EMBED_MODEL);
    await page.selectValue(`select[x-model="task"]`, "enrich");
    await page.waitFor(`!${remoteBox}.disabled`, 5000, "consent box unlocks");

    page.requests = [];
    await clickButton(page, "Run task");
    await page.waitFor(
      `document.querySelector(".message.is-danger")?.textContent.includes("off-machine")`,
      5000,
      "missing consent is explained",
    );
    check(
      "cloud model without consent starts nothing",
      !page.requestMade("POST", "/api/ops") && ollama.content.length === 0,
      `${page.requestSummary()} content: ${ollama.content}`,
    );

    await page.eval(`${remoteBox}.click()`);
    await clickButton(page, "Run task");
    await page.waitFor(
      `${component}.jobs.some((job) => job.op === "enrich" && job.status !== "running")`,
      30000,
      "enrich job finishes",
    );
    const job = await page.eval(
      `(({ status, detail, error }) => [status, detail, error].join(" "))(
        ${component}.jobs.find((job) => job.op === "enrich"))`,
    );
    check(
      "consent sends content to the chosen model only",
      page.requestBody("/api/ops").includes('"allow_remote":true') &&
        ollama.content.length > 0 &&
        ollama.content.every((model) => model === CLOUD_MODEL),
      `${page.requestBody("/api/ops")} content: ${ollama.content} job: ${job}`,
    );
    await page.waitFor(idle, 30000, "idle after consent test");

    // An estimate must carry the same choices without sending any content.
    await page.eval(`${remoteBox}.click()`);
    await page.eval(`${box("external")}.click()`);
    await page.eval(`${box("webVerify")}.click()`);
    await page.selectValue(`select[x-model="task"]`, "freshness");
    page.requests = [];
    const sent = ollama.content.length;
    await clickButton(page, "Estimate work");
    await page.waitFor(
      `!${component}.estimating && ${component}.estimate !== null`,
      15000,
      "estimate shown",
    );
    const body = page.requestBody("/api/ops");
    check(
      "estimate carries external and web-verify and sends no content",
      ['"dry_run":true', '"external":true', '"web_verify":true'].every((flag) =>
        body.includes(flag),
      ) &&
        body.includes('"allow_remote":false') &&
        ollama.content.length === sent,
      body,
    );

    await page.eval(`${box("external")}.click()`);
    await page.eval(`${box("webVerify")}.click()`);
    await page.selectValue("#generation-model", "");
    await page.selectValue("#embedding-model", "");
    await clickButton(page, "LLM configuration");
    await page.waitFor(`!(${panel})`, 5000, "model panel closes");
  } finally {
    await ollama.close();
  }
}

// language switches to Danish, checks it survives navigation, and returns to
// the browser's own language.
export async function language({ page, check, open }) {
  const menu = `Boolean(document.querySelector(".kbm-navbar .dropdown.is-active"))`;
  const trigger = `document.querySelector(".kbm-navbar .dropdown-trigger button").click()`;
  const state = `({ lang: document.documentElement.lang,
    home: document.querySelector('.kbm-aside a[href="/"]').textContent.trim() })`;
  await page.eval(trigger);
  await page.waitFor(menu, 5000, "language menu opens");
  await page.eval(`document.querySelector("h1").click()`);
  await page.waitFor(`!${menu}`, 5000, "click outside closes the menu");

  const english = await page.eval(state);
  page.requests = [];
  await page.eval(trigger);
  await clickButton(page, "Dansk", ".dropdown-menu");
  await page.waitFor(`${state}.lang === "da"`, 5000, "Danish applied");
  const requested = page.requestMade("GET", "/api/i18n?lang=da");
  await open("/report");
  await page.waitFor(`${state}.lang === "da"`, 5000, "Danish survives");
  const danish = await page.eval(state);
  await page.eval(trigger);
  await page.eval(
    `document.querySelector(".dropdown-menu .dropdown-item").click()`,
  );
  await page.waitFor(
    `${state}.lang === ${JSON.stringify(english.lang)} &&
      ${state}.home === ${JSON.stringify(english.home)}`,
    5000,
    "automatic language restored",
  );
  check(
    "language choice translates the page and persists",
    requested &&
      danish.home !== english.home &&
      (await page.eval(`localStorage.getItem("kbm.locale")`)) === null,
    JSON.stringify({ english, danish }),
  );
}

// mobileMenu needs a viewport below the sidebar breakpoint.
export async function mobileMenu({ page, check }) {
  const shown = `(document.querySelector(".kbm-aside").getBoundingClientRect().right > 1)`;
  const burger = `document.querySelector(".kbm-aside-burger").click()`;
  const hidden = !(await page.eval(shown));
  const exits = {
    burger: () => page.eval(burger),
    overlay: () =>
      page.eval(`document.querySelector(".kbm-aside-overlay").click()`),
    Escape: () => pressKey(page, "Escape"),
  };
  for (const [name, close] of Object.entries(exits)) {
    await page.eval(burger);
    await page.waitFor(shown, 5000, "mobile menu opens");
    await close();
    await page.waitFor(`!${shown}`, 5000, `${name} closes the mobile menu`);
  }
  check("mobile menu starts closed and opens on demand", hidden);
}

export async function reportPages({ page, check }) {
  const name = `document.querySelector("tr.report-repo-row strong").textContent`;
  await page.eval(`${component}.reportPageSize = 1`);
  const first = await page.eval(name);
  await clickButton(page, "Next");
  await page.waitFor(`${name} !== ${JSON.stringify(first)}`, 5000);
  const atEnd = await page.eval(
    `${visible("button")}.find((el) => el.textContent.trim() === "Next").disabled`,
  );
  await clickButton(page, "Previous");
  await page.waitFor(`${name} === ${JSON.stringify(first)}`, 5000);
  check("repository pages move forward and back", atEnd);
  await page.eval(`${component}.reportPageSize = 8`);
}

// expandTodos needs one expanded repository on the open-work page.
export async function expandTodos({ page, check }) {
  const details = `document.querySelectorAll("tr.report-expanded-row").length`;
  await clickButton(page, "Collapse", ".todo-repo-row");
  await page.waitFor(`${details} === 0`, 5000, "open work collapses");
  await clickButton(page, "Expand", ".todo-repo-row");
  await page.waitFor(`${details} === 1`, 5000, "open work expands");
  check(
    "open-work rows report their state to assistive technology",
    (await page.eval(
      `document.querySelector(".todo-repo-row button").getAttribute("aria-expanded")`,
    )) === "true",
  );
}
