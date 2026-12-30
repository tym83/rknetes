// A lab page: a manifest goes to the engine, and what the agencies made of it
// comes back.
import { pass } from "./passed.js";

const $ = (selector) => document.querySelector(selector);

// element("td", {}, "x") makes an element; text is never read as HTML.
function element(tag, attributes = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attributes)) e.setAttribute(k, v);
  e.append(...children);
  return e;
}

function show({ head, rows, remarks }) {
  const table = element("div", { class: "wide", tabindex: "0", role: "region", "aria-label": "Result" }, element("table", {},
    element("thead", {}, element("tr", {}, ...head.map((h) => element("th", { scope: "col" }, h)))),
    element("tbody", {}, ...(rows ?? []).map((r) => element("tr", {}, ...r.map((c) => element("td", {}, c)))))));
  return [table, ...(remarks ?? []).map((r) => element("p", { class: "remark" }, r))];
}

// load starts the engine and returns its function.
async function load() {
  await import("./wasm_exec.js");
  const go = new globalThis.Go();
  const ready = new Promise((resolve) => globalThis.addEventListener("rknetes-office-ready", resolve, { once: true }));
  const response = await fetch("office.wasm");
  if (!response.ok) throw new Error(`office.wasm: ${response.status}`);
  const { instance } = await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject);
  go.run(instance);
  await ready;
  return (request) => {
    const answer = globalThis.rknetesOffice(JSON.stringify(request));
    if (answer instanceof Error) throw answer;
    return JSON.parse(answer);
  };
}

async function start(lab) {
  const [file, result, verdict] = [$("#file"), $("#result"), $("#verdict")];
  try {
    const [ask, first] = await Promise.all([load(), fetch(`start/${lab}.yaml`).then((r) => {
      if (!r.ok) throw new Error(`start/${lab}.yaml: ${r.status}`);
      return r.text();
    })]);
    const apply = () => {
      try {
        const answer = ask({ lab, file: file.value });
        result.replaceChildren(...show(answer));
        return answer.missing;
      } catch (e) {
        result.replaceChildren(element("p", { class: "bad" }, e.message));
        return "The manifest was not accepted.";
      }
    };
    const clear = () => { verdict.textContent = ""; verdict.className = ""; };
    $("#try").addEventListener("click", () => { clear(); apply(); });
    $("#reset").addEventListener("click", () => { clear(); file.value = first; result.replaceChildren(); });
    $("#check").addEventListener("click", () => {
      const missing = apply();
      verdict.className = missing ? "bad" : "good";
      verdict.textContent = missing || "Done.";
      if (!missing) pass(lab);
    });
    file.value = first;
    for (const control of document.querySelectorAll("[data-wait]")) control.disabled = false;
    verdict.textContent = "";
    document.body.dataset.ready = "true";
  } catch (e) {
    verdict.className = "bad";
    verdict.textContent = `The lab did not start: ${e.message}`;
    throw e;
  }
}

start(document.body.dataset.lab);
