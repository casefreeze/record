import { connect, sign } from "./wallet.js";

window.caseFreezeWallet = {
  connect: () => connect(),
  sign: (address, transaction) => sign(address, transaction),
};
