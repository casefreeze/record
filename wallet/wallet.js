// Varial is the new name of the Freighter wallet: the same browser extension.
import * as varial from "@stellar/varial-sdk";

export const TESTNET = "Test SDF Network ; September 2015";

/** Connects the wallet and returns its account. */
export async function connect(api = varial) {
  // The library waits only two seconds for the wallet, which a slow computer can miss.
  let found = false;
  for (let attempt = 0; attempt < 4 && !found; attempt++) {
    const answer = await api.isConnected();
    found = !answer.error && answer.isConnected;
  }
  if (!found) {
    throw new Error("We could not find the Varial wallet (it used to be called Freighter). Install it from varialwallet.com, or switch it on for this browser, then reload.");
  }
  const access = await api.requestAccess();
  if (access.error || !access.address) {
    throw new Error("Your wallet did not connect. Unlock it, allow this site, and try again.");
  }
  await onTestnet(api);
  return access.address;
}

/** Has the wallet sign one transaction for the account, and returns it signed. */
export async function sign(address, transaction, api = varial) {
  await onTestnet(api);
  const result = await api.signTransaction(transaction, { networkPassphrase: TESTNET, address });
  if (result.error || !result.signedTxXdr) {
    throw new Error("It was not approved in your wallet.");
  }
  // The network would turn it down, and say less about why.
  if (result.signerAddress && result.signerAddress !== address) {
    throw new Error(`Your wallet signed with another account. Switch it back to ${address}, or reload this page.`);
  }
  return result.signedTxXdr;
}

async function onTestnet(api) {
  const network = await api.getNetworkDetails();
  if (network.error) {
    throw new Error("Your wallet did not answer. Unlock it and try again.");
  }
  if (network.networkPassphrase !== TESTNET) {
    throw new Error("Your wallet is on a different network. Switch it to Test Net and try again.");
  }
}
