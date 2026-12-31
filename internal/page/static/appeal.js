// Draws the holder's page. What is said about a case, and what is sent, comes from the Go program in appeal.wasm.
// The wallet is in wallet.js.
const page = document.querySelector(".holder");
const find = (selector) => page.querySelector(selector);
let account = "";
let shown = "";

function say(text, tx) {
  const said = find(".said");
  said.textContent = text;
  // What was pressed may be far down the page.
  if (text) said.scrollIntoView({ block: "nearest" });
  if (!tx) return;
  const link = document.createElement("a");
  link.href = `https://stellar.expert/explorer/testnet/tx/${tx}`;
  link.target = "_blank";
  link.rel = "noopener";
  link.textContent = "See the transaction";
  said.append(" ", link);
}

function busy(text) {
  find(".busy").hidden = !text;
  find(".busy").textContent = text;
  if (text) find(".busy").scrollIntoView({ block: "nearest" });
  for (const control of page.querySelectorAll("button, input")) control.disabled = Boolean(text);
}

// Does one thing at a time, and says why when it did not work. unconfirmed is for a step that was sent and may
// have gone through all the same.
async function doing(text, job, failed, unconfirmed) {
  busy(text);
  let why = "";
  try {
    await job();
  } catch (error) {
    why = String(error.message ?? error);
  }
  busy("");
  if (why) say(unconfirmed && why.includes("not confirmed") ? unconfirmed : `${failed} ${why}`);
}

const signing = (transaction) => window.caseFreezeWallet.sign(account, transaction);

function element(tag, text, className) {
  const made = document.createElement(tag);
  if (text) made.textContent = text;
  if (className) made.className = className;
  return made;
}

function caseOf(view, one) {
  const card = element("article", "", "card");
  card.append(element("h2", `Case ${one.id}, opened ${one.opened}`));
  const facts = element("dl", "", "facts");
  for (const [name, value] of [["What happens next", one.next], ["Order", one.order], ["Your appeal", one.appeal], ["Fingerprint of the reason", one.reason]]) {
    facts.append(element("dt", name), element("dd", value));
  }
  card.append(facts, element("p", "A fingerprint is not the document. Ask the issuer for the reason and the order themselves.", "small"));
  if (one.canAppeal) card.append(appealFor(view, one));
  if (one.canRelease) card.append(releaseFor(view, one));
  return card;
}

function appealFor(view, one) {
  const form = element("form", "", "appeal");
  const label = element("label", "Your appeal: a file saying why the freeze is wrong");
  const file = element("input");
  file.type = "file";
  file.required = true;
  file.id = `appeal-${one.id}`;
  label.htmlFor = file.id;
  const rule = "The file stays on your computer: only its fingerprint goes on the network. You have one appeal for each case.";
  form.append(label, file, element("p", rule, "small"));
  if (one.warning) form.append(element("p", one.warning, "alert"));
  form.append(element("button", "Sign and send my appeal"));
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    doing("Approve the appeal in your wallet. Then wait for the network.", async () => {
      const bytes = await file.files[0].arrayBuffer();
      if (bytes.byteLength === 0) throw new Error("The file is empty.");
      const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", bytes));
      const fingerprint = [...digest].map((byte) => byte.toString(16).padStart(2, "0")).join("");
      const name = file.files[0].name;
      const { tx } = JSON.parse(await window.casefreeze.appeal(view.rules, account, one.id, fingerprint, signing));
      await done(shown, `Your appeal is on case ${one.id}. Keep ${name} exactly as it is, and send it to the reviewer ` +
        "or the issuer. After a practice freeze there is nobody to send it to.", tx);
    }, "Your appeal did not go through:",
    "Your appeal was sent, but the network has not confirmed it. Wait a minute, then press Look before you try again.");
  });
  return form;
}

function releaseFor(view, one) {
  const box = element("div", "", "release");
  const button = element("button", "Release me");
  button.type = "button";
  button.addEventListener("click", () => doing("Approve the release in your wallet. Then wait for the network.",
    async () => {
      const { tx } = JSON.parse(await window.casefreeze.release(view.rules, account, one.id, signing));
      await done(shown, `Case ${one.id} is released.`, tx);
    }, "The release did not go through:",
    "The release was sent, but the network has not confirmed it. Wait a minute, then press Look before you try again."));
  box.append(element("p", "Your wallet sends the release and pays the network's fee, in test money.", "small"), button);
  return box;
}

async function read(token) {
  find(".standing").replaceChildren();
  const view = JSON.parse(await window.casefreeze.look(token, account));
  shown = token;
  const state = element("p", `${view.token}: ${view.says}`, view.frozen ? "state frozen" : "state");
  find(".standing").append(state, ...view.cases.map((one) => caseOf(view, one)));
}

// Says what has been done, then shows it. A read that fails here takes nothing back.
async function done(token, message, tx) {
  say(message, tx);
  try {
    await read(token);
  } catch {
    say(`${message} The page could not read your case just now: press Look.`, tx);
  }
}

const look = (token) => doing("Asking the network...", async () => {
  say("");
  await read(token);
}, "Could not check, which does not mean you are not frozen:");

find(".connect").addEventListener("click", async () => {
  await doing("Open your wallet...", async () => {
    account = await window.caseFreezeWallet.connect();
    find(".connect").hidden = true;
    find(".you").hidden = false;
    find(".you code").textContent = account;
    find(".token").hidden = false;
    find(".practice").hidden = false;
    say("Type your token, or get a practice freeze below.");
  }, "Not connected:");
  const token = new URLSearchParams(location.search).get("token");
  if (account && token) {
    find("#token").value = token;
    await look(token);
  }
});

find(".token").addEventListener("submit", (event) => {
  event.preventDefault();
  look(find("#token").value.trim());
});

find(".practice button").addEventListener("click", () => doing("Starting. This takes a minute or two.", async () => {
  say("");
  const { token } = JSON.parse(await window.casefreeze.practice(account, page.dataset.example, signing, busy));
  find("#token").value = token;
  history.replaceState(null, "", `?token=${encodeURIComponent(token)}`);
  await done(token, "You are now frozen, for practice.");
}, "The practice freeze did not work:",
  "The network did not confirm a step in time, which happens on the test network. Wait a minute, then try again."));

window.casefreezeReady = () => {
  say("");
  find(".connect").hidden = false;
};

const go = new Go();
WebAssembly.instantiateStreaming(fetch("appeal.wasm"), go.importObject)
  .then((loaded) => go.run(loaded.instance))
  .catch((error) => say(`The program could not be loaded: ${error}`));
