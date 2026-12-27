// Draws the try-it-yourself page. The story itself is the Go program in try.wasm.
const play = document.querySelector(".play");
const find = (selector) => play.querySelector(selector);
const buttons = [...play.querySelectorAll("button")];
let view = null;

// What to ask for, by what the story wants next.
const asks = {
  freeze: "Try sending some. Then let an officer freeze you.",
  confirm: "Try to send now. Then a second officer adds an order.",
  appeal: "An order does not expire on its own. Your way out is to appeal.",
  accept: "Now you are the reviewer. Was the freeze right?",
  "": "That is one whole case. Reload the page to start again.",
};

function show() {
  for (const button of buttons) {
    const action = button.dataset.action;
    button.hidden = !view ? action !== "start"
      : !((action === "send" && view.balance > 0) || action === view.next || (action === "keep" && view.next === "accept"));
  }
  if (!view) return;
  find(".wallet").hidden = false;
  find(".balance").textContent = `You have ${view.balance} DEMO.`;
  find(".state").textContent = view.frozen ? "Frozen: you cannot send." : "Free to send.";
  play.classList.toggle("frozen", view.frozen);
  find(".contract").href = `https://stellar.expert/explorer/testnet/contract/${view.contract}`;
  find(".ask").textContent = asks[view.next];
}

function log(text, tx, kind) {
  const item = document.createElement("li");
  item.className = kind || "";
  item.append(text);
  if (tx) {
    const link = document.createElement("a");
    link.href = `https://stellar.expert/explorer/testnet/tx/${tx}`;
    link.target = "_blank";
    link.rel = "noopener";
    link.textContent = "See the transaction";
    item.append(" ", link);
  }
  find(".log").prepend(item);
}

function busy(text) {
  find(".busy").hidden = !text;
  find(".busy").textContent = text;
  for (const button of buttons) button.disabled = Boolean(text);
}

function failed(why) {
  log(`That did not work: ${why}. The test network is sometimes busy, so try again.`, "", "refused");
}

async function act(action) {
  busy(action === "start" ? "Starting. This takes a minute or so." : "Asking the network...");
  try {
    const reply = JSON.parse(await window.caseFreeze(action, play.dataset.example, busy));
    view = reply.view;
    if (reply.failed) failed(reply.failed);
    else log(reply.outcome.text, reply.outcome.tx, reply.outcome.refused ? "refused" : "");
  } catch (error) {
    failed(error);
  }
  busy("");
  show();
  // The button that was pressed may be gone: keep a keyboard user at the next step.
  if (document.activeElement === document.body) (buttons.find((button) => !button.hidden && button.dataset.action !== "send") ?? buttons.find((button) => !button.hidden))?.focus();
}

for (const button of buttons) button.addEventListener("click", () => act(button.dataset.action));

window.caseFreezeReady = () => {
  find(".ask").textContent = "Press Start to get your tokens.";
  show();
};

const go = new Go();
WebAssembly.instantiateStreaming(fetch("try.wasm"), go.importObject)
  .then((loaded) => go.run(loaded.instance))
  .catch((error) => {
    find(".ask").textContent = `The program could not be loaded: ${error}`;
  });
