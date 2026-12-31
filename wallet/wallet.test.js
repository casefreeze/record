import assert from "node:assert/strict";
import { test } from "node:test";
import { connect, sign, TESTNET } from "./wallet.js";

const address = "GC3SVGA573SVB55W6LHKSDP5T3MBH4DZI5PIXR6L7I25V2IOQCNAKNEP";

// A wallet that does as it should, with any part of it replaced.
const wallet = (other = {}) => ({
  isConnected: async () => ({ isConnected: true }),
  requestAccess: async () => ({ address }),
  getNetworkDetails: async () => ({ networkPassphrase: TESTNET }),
  signTransaction: async (xdr) => ({ signedTxXdr: `signed ${xdr}` }),
  ...other,
});

test("connects and signs", async () => {
  assert.equal(await connect(wallet()), address);
  assert.equal(await sign(address, "appeal", wallet()), "signed appeal");
});

test("waits for a wallet that is slow to answer", async () => {
  let asked = 0;
  const slow = wallet({ isConnected: async () => ({ isConnected: ++asked === 3 }) });
  assert.equal(await connect(slow), address);
});

test("says so when there is no wallet", async () => {
  await assert.rejects(connect(wallet({ isConnected: async () => ({ isConnected: false }) })), /could not find/);
});

test("refuses a wallet on another network, to connect or to sign", async () => {
  const mainnet = wallet({
    getNetworkDetails: async () => ({ networkPassphrase: "Public Global Stellar Network ; September 2015" }),
    signTransaction: async () => assert.fail("asked to sign"),
  });
  await assert.rejects(connect(mainnet), /Test Net/);
  await assert.rejects(sign(address, "appeal", mainnet), /Test Net/);
});

test("says a wallet that does not answer is not on another network", async () => {
  const locked = wallet({ getNetworkDetails: async () => ({ error: { message: "locked" } }) });
  await assert.rejects(connect(locked), /did not answer/);
});

test("says so when the wallet signed with another of its accounts", async () => {
  const other = wallet({ signTransaction: async () => ({ signedTxXdr: "signed", signerAddress: "GOTHER" }) });
  await assert.rejects(sign(address, "appeal", other), /another account/);
  const same = wallet({ signTransaction: async () => ({ signedTxXdr: "signed", signerAddress: address }) });
  assert.equal(await sign(address, "appeal", same), "signed");
});

test("says when it is not approved", async () => {
  const declines = wallet({ signTransaction: async () => ({ error: { message: "declined" } }) });
  await assert.rejects(sign(address, "appeal", declines), /not approved/);
});
