package xcb

import (
	"bytes"
	"math/big"
	"strings"

	"github.com/core-coin/go-core/v2/common"
	"github.com/core-coin/go-core/v2/common/hexutil"
	"github.com/core-coin/go-core/v2/crypto"
	"github.com/golang/glog"

	"github.com/cryptohub-digital/blockbook/bchain"
)

// A PayTo payment goes to a deposit address. It belongs to a small wallet contract and follows
// (CREATE2) from the PayTo contract, a salt and the code of the wallet. To pay out XCB, the PayTo
// contract is called with adminTransferNative(bytes32 salt, address to, uint256 amount) and lets
// the wallet send the amount. That is an internal call without an event: the value of the
// transaction is 0, only its input data say how much went from which deposit address to whom.

const payToTransferNativeMethodSignature = "0xcab4898d" // adminTransferNative(bytes32,address,uint256)

// 0x, the method signature and three words
const payToTransferNativePayloadLen = len(payToTransferNativeMethodSignature) + 3*64

// parsePayToContracts returns the code hash of the deposit wallets for each configured PayTo contract.
// It must be called after the network id is set, the address prefix depends on it.
// A wrong entry is skipped, the payouts of that contract are then shown as transactions with value 0.
func parsePayToContracts(config map[string]string) map[common.Address][]byte {
	contracts := make(map[common.Address][]byte, len(config))
	for contract, walletCodeHash := range config {
		address, err := common.HexToAddress(contract)
		if err != nil || !common.IsHexAddress(contract) {
			glog.Errorf("payToContracts: skipping %q, not an address of this network", contract)
			continue
		}
		hash, err := common.Hex2BytesWithError(walletCodeHash)
		if err != nil || len(hash) != common.HashLength {
			glog.Errorf("payToContracts: skipping %v, wrong code hash of the deposit wallets %q", contract, walletCodeHash)
			continue
		}
		contracts[address] = hash
		glog.Info("payToContracts: showing the XCB payouts of ", address)
	}
	return contracts
}

// CoreCoinTypeGetInternalTransfersFromTx returns the XCB transfer made by a payout of a PayTo contract.
// It is nil for every other transaction and whenever the transfer cannot be told exactly.
func (p *CoreCoinParser) CoreCoinTypeGetInternalTransfersFromTx(tx *bchain.Tx) []bchain.EthereumInternalTransfer {
	csd, ok := tx.CoinSpecificData.(CoreCoinSpecificData)
	if !ok || csd.Tx == nil {
		return nil
	}
	if len(csd.Tx.Payload) != payToTransferNativePayloadLen || !strings.HasPrefix(csd.Tx.Payload, payToTransferNativeMethodSignature) {
		return nil
	}
	// a pending or failed transaction did not move anything
	if GetCoreCoinTxData(tx).Status != TxStatusOK {
		return nil
	}
	contract, _ := common.HexToAddress(csd.Tx.To) // only valid addresses are on the list
	walletCodeHash, ok := p.payToContracts[contract]
	if !ok {
		return nil
	}
	data, err := hexutil.Decode(csd.Tx.Payload)
	if err != nil {
		return nil
	}
	salt, to, amount := data[4:36], data[36:68], new(big.Int).SetBytes(data[68:])
	// an address has 22 bytes, the word is padded by zeros
	if !bytes.Equal(to[:10], make([]byte, 10)) {
		return nil
	}
	receiver, err := decodeAddress(to[10:])
	if err != nil {
		return nil
	}
	// the contract understands 0 as the whole balance, how much that was is not in the data
	if amount.Sign() == 0 {
		return nil
	}
	return []bchain.EthereumInternalTransfer{{
		Type:  bchain.CALL,
		From:  crypto.CreateAddress2(contract, common.BytesToHash(salt), walletCodeHash).Hex(),
		To:    receiver,
		Value: *amount,
	}}
}
