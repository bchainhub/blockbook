package xcb

import (
	"encoding/json"
	"math/big"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/core-coin/go-core/v2/common"

	"github.com/cryptohub-digital/blockbook/bchain"
)

const (
	payToMainnet  = "cb52e9eb6abda6829899e7c9461ab751f7d5cc477ac0"
	payToDevin    = "ab6043b7807a0246694f18eae75a2bcbd9a22fcc49ee"
	payToDevinOld = "ab985a153ed3ba70956b80e9a684b866085f35d1f5b1"

	// XCB payouts as the nodes return them
	payToPayoutTxid      = "0x76747e26d3b339b4e4b90aad7c93dd89d55f9a674d0915ecd36205dd6b863946"
	payToFeeTxid         = "0x456722653113db556b64dcbeedbd6e22f7248bcb57bb0760192c2fb92f78b979"
	payToShare1Txid      = "0xce923325302515adef5d0a3eb745c5689fa42454a1b35e34ce5210476c814295"
	payToShare2Txid      = "0xb72aef24c87117d68656cbe469188e8fe4e08ec784248c8def2e9a6310c6ef6e"
	payToShare3Txid      = "0x41e1867202b043fc7f2ec2f9f1d7e941aa7398bf8d30e8f666dca7911b689964"
	payToShare4Txid      = "0x4767f68972cb521198e82cecb22c6056e09afd33faaf6d9550ea5e3107317d3c"
	payToDevinPayoutTxid = "0x802b98ced77860f77aeace1ca86618b2621b48ad99578dbc5b38757b4d964661"
	payToDevinOldTxid    = "0xc8a3c013167568a865003e75663441176df63e08b3c4e243d5ac35de73515597"
	// other transactions
	payToTokenPayoutTxid = "0x6b6abd315b084486d5881be8a92da7e9ee383313674a2f76cc4ec8a6eb4cfdd2"
	payToPlainTxid       = "0x7157ac075071e47bc918028423ea188f2e651673dc4a798ab5bce7e68b70d789"
)

// payToTx returns a fresh copy of a recorded transaction
func payToTx(t *testing.T, txid string) CoreCoinSpecificData {
	t.Helper()
	b, err := os.ReadFile("testdata/payto.json")
	if err != nil {
		t.Fatal(err)
	}
	var txs map[string]CoreCoinSpecificData
	if err := json.Unmarshal(b, &txs); err != nil {
		t.Fatal(err)
	}
	csd, ok := txs[txid]
	if !ok {
		t.Fatalf("%v is not recorded", txid)
	}
	return csd
}

// payToParser returns a parser with the PayTo contracts that the shipped configuration has for the network
func payToParser(t *testing.T, network common.NetworkID) *CoreCoinParser {
	t.Helper()
	previous := common.DefaultNetworkID
	common.DefaultNetworkID = network
	t.Cleanup(func() { common.DefaultNetworkID = previous })

	coin := map[common.NetworkID]string{common.Mainnet: "corecoin", common.Devin: "corecoin_testnet"}[network]
	b, err := os.ReadFile("../../../configs/coins/" + coin + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Blockbook struct {
			BlockChain struct {
				AdditionalParams Configuration `json:"additional_params"`
			} `json:"block_chain"`
		} `json:"blockbook"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	p := NewCoreCoinParser(1)
	p.payToContracts = parsePayToContracts(c.Blockbook.BlockChain.AdditionalParams.PayToContracts)
	return p
}

func TestPayTo_payoutIsInternalTransfer(t *testing.T) {
	tests := []struct {
		name     string
		network  common.NetworkID
		txid     string
		from, to string
		value    string
	}{
		{"payout", common.Mainnet, payToPayoutTxid, "cb36a3d345c69e63fbb8581566b36f87b1553626fce8", "cb408212e7cf4d5d2b7c83d95550437ed1b37c32b239", "68927755740000000000"},
		{"fee of the same deposit", common.Mainnet, payToFeeTxid, "cb36a3d345c69e63fbb8581566b36f87b1553626fce8", "cb662192d2b9f9db5770574a8513e54170ba69ea3683", "2131786260000000000"},
		{"share 1 of 4", common.Mainnet, payToShare1Txid, "cb1487764180c9897e29634377b6ac55b5171c867c86", "cb71a7bb661b3e385cdd559eeb68eea582b36852932f", "140474874648000000000"},
		{"share 2 of 4", common.Mainnet, payToShare2Txid, "cb1487764180c9897e29634377b6ac55b5171c867c86", "cb408212e7cf4d5d2b7c83d95550437ed1b37c32b239", "17559359331000000000"},
		{"share 3 of 4", common.Mainnet, payToShare3Txid, "cb1487764180c9897e29634377b6ac55b5171c867c86", "cb71a7bb661b3e385cdd559eeb68eea582b36852932f", "17559359331000000000"},
		{"share 4 of 4", common.Mainnet, payToShare4Txid, "cb1487764180c9897e29634377b6ac55b5171c867c86", "cb662192d2b9f9db5770574a8513e54170ba69ea3683", "5430729690000000000"},
		{"Devin", common.Devin, payToDevinPayoutTxid, "ab104b147ecae8496a361e496e68bc67c1e688bed6cd", "ab871c94dbb4f4cea72800a72db36028d5b08f304596", "250001000000000000"},
		{"Devin, first contract", common.Devin, payToDevinOldTxid, "ab02f6655bcb25c7accf6fc4b905aa4d6e3cebec858a", "ab5954d6b602b124437ce87254ac6352e5d015644069", "1000000000000000"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := payToParser(t, tt.network)
			csd := payToTx(t, tt.txid)
			value, _ := new(big.Int).SetString(tt.value, 10)
			want := []bchain.EthereumInternalTransfer{{Type: bchain.CALL, From: tt.from, To: tt.to, Value: *value}}

			fresh, err := p.xcbTxToTx(csd.Tx, csd.Receipt, 1, 1)
			if err != nil {
				t.Fatal(err)
			}
			if got := p.CoreCoinTypeGetInternalTransfersFromTx(fresh); !reflect.DeepEqual(got, want) {
				t.Errorf("from the node: got %+v, want %+v", got, want)
			}

			packed, err := p.PackTx(fresh, 1, 1)
			if err != nil {
				t.Fatal(err)
			}
			cached, _, err := p.UnpackTx(packed)
			if err != nil {
				t.Fatal(err)
			}
			if got := p.CoreCoinTypeGetInternalTransfersFromTx(cached); !reflect.DeepEqual(got, want) {
				t.Errorf("from the cache: got %+v, want %+v", got, want)
			}
		})
	}
}

func TestPayTo_otherTransactionsStayAsTheyAre(t *testing.T) {
	// words of the recorded payout
	const (
		salt     = "9d82b54e0a6829282bf0388825a7ff052d077faa38575829315e62f4e1a49e1c"
		receiver = "00000000000000000000cb408212e7cf4d5d2b7c83d95550437ed1b37c32b239"
		amount   = "000000000000000000000000000000000000000000000003bc9094a68f979800"
		zero     = "0000000000000000000000000000000000000000000000000000000000000000"
		method   = "0xcab4898d"
	)
	payload := func(p string) func(*CoreCoinSpecificData) {
		return func(csd *CoreCoinSpecificData) { csd.Tx.Payload = p }
	}
	tests := []struct {
		name   string
		txid   string
		change func(*CoreCoinSpecificData) // turns the recorded transaction into the one to test
	}{
		{"token payout", payToTokenPayoutTxid, nil},
		{"plain transfer", payToPlainTxid, nil},
		{"failed", payToPayoutTxid, func(csd *CoreCoinSpecificData) { csd.Receipt.Status = "0x0" }},
		{"unknown status", payToPayoutTxid, func(csd *CoreCoinSpecificData) { csd.Receipt.Status = "" }},
		{"pending", payToPayoutTxid, func(csd *CoreCoinSpecificData) { csd.Receipt = nil }},
		{"same method of another contract", payToPayoutTxid, func(csd *CoreCoinSpecificData) { csd.Tx.To = "cb136def2d2d213bbf6048b2d457c84166cab8acafe2" }},
		{"contract creation", payToPayoutTxid, func(csd *CoreCoinSpecificData) { csd.Tx.To = "" }},
		{"receiver of the call is garbage", payToPayoutTxid, func(csd *CoreCoinSpecificData) { csd.Tx.To = "not an address" }},
		{"another method", payToPayoutTxid, payload("0xcab4898e" + salt + receiver + amount)},
		{"without amount", payToPayoutTxid, payload(method + salt + receiver)},
		{"one byte short", payToPayoutTxid, payload(method + salt + receiver + amount[2:])},
		{"one byte too long", payToPayoutTxid, payload(method + salt + receiver + amount + "00")},
		{"one word too long", payToPayoutTxid, payload(method + salt + receiver + amount + zero)},
		{"amount 0", payToPayoutTxid, payload(method + salt + receiver + zero)},
		{"more than an address in the word", payToPayoutTxid, payload(method + salt + "01" + receiver[2:] + amount)},
		{"receiver with a wrong checksum", payToPayoutTxid, payload(method + salt + strings.Replace(receiver, "cb40", "cb41", 1) + amount)},
		{"receiver of another network", payToPayoutTxid, payload(method + salt + "00000000000000000000ab871c94dbb4f4cea72800a72db36028d5b08f304596" + amount)},
		{"no hex", payToPayoutTxid, payload(method + strings.Repeat("z", 3*64))},
		{"method only", payToPayoutTxid, payload(method)},
		{"no data", payToPayoutTxid, payload("0x")},
		{"empty data", payToPayoutTxid, payload("")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := payToParser(t, common.Mainnet)
			csd := payToTx(t, tt.txid)
			if tt.change != nil {
				tt.change(&csd)
			}
			if got := p.CoreCoinTypeGetInternalTransfersFromTx(&bchain.Tx{CoinSpecificData: csd}); got != nil {
				t.Errorf("got %+v, want nothing", got)
			}
		})
	}
}

// every cut of the data must be refused, none may end in a panic
func TestPayTo_cutData(t *testing.T) {
	p := payToParser(t, common.Mainnet)
	csd := payToTx(t, payToPayoutTxid)
	full := csd.Tx.Payload
	for i := range full {
		csd.Tx.Payload = full[:i]
		if got := p.CoreCoinTypeGetInternalTransfersFromTx(&bchain.Tx{CoinSpecificData: csd}); got != nil {
			t.Fatalf("%d of %d characters: got %+v, want nothing", i, len(full), got)
		}
	}
	csd.Tx.Payload = full
	if got := p.CoreCoinTypeGetInternalTransfersFromTx(&bchain.Tx{CoinSpecificData: csd}); len(got) != 1 {
		t.Fatalf("the whole data: got %+v, want one transfer", got)
	}
}

func TestPayTo_missingData(t *testing.T) {
	p := payToParser(t, common.Mainnet)
	for name, data := range map[string]interface{}{
		"nothing":        nil,
		"another type":   "text",
		"no transaction": CoreCoinSpecificData{},
	} {
		if got := p.CoreCoinTypeGetInternalTransfersFromTx(&bchain.Tx{CoinSpecificData: data}); got != nil {
			t.Errorf("%v: got %+v, want nothing", name, got)
		}
	}
}

func TestPayTo_withoutConfiguration(t *testing.T) {
	p := payToParser(t, common.Mainnet)
	p.payToContracts = parsePayToContracts(nil)
	if got := p.CoreCoinTypeGetInternalTransfersFromTx(&bchain.Tx{CoinSpecificData: payToTx(t, payToPayoutTxid)}); got != nil {
		t.Errorf("got %+v, want nothing", got)
	}
}

func TestPayTo_shippedConfiguration(t *testing.T) {
	for network, want := range map[common.NetworkID][]string{
		common.Mainnet: {payToMainnet},
		common.Devin:   {payToDevin, payToDevinOld},
	} {
		p := payToParser(t, network)
		if len(p.payToContracts) != len(want) {
			t.Errorf("network %v: %d contracts, want %d", network, len(p.payToContracts), len(want))
		}
		for _, a := range want {
			address, err := common.HexToAddress(a)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := p.payToContracts[address]; !ok {
				t.Errorf("network %v: %v is missing", network, a)
			}
		}
	}
}

func TestPayTo_wrongConfigurationIsSkipped(t *testing.T) {
	payToParser(t, common.Mainnet) // sets the network
	const hash = "0x7c41e2e454b3a9b2e42a2a282075cf3f0ccc3881efda9a73d34ccf18753b1c4d"
	got := parsePayToContracts(map[string]string{
		payToMainnet:        hash,
		"":                  hash,
		"cb52":              hash,
		payToMainnet + "00": hash,
		"cb53e9eb6abda6829899e7c9461ab751f7d5cc477ac0": hash, // wrong checksum
		payToDevin: hash, // another network
		"cb136def2d2d213bbf6048b2d457c84166cab8acafe2": "",
		"cb408212e7cf4d5d2b7c83d95550437ed1b37c32b239": hash[:64],
		"cb71a7bb661b3e385cdd559eeb68eea582b36852932f": "0x" + strings.Repeat("z", 64),
	})
	if len(got) != 1 {
		t.Errorf("got %d contracts, want only %v: %v", len(got), payToMainnet, got)
	}
	address, _ := common.HexToAddress(payToMainnet)
	if common.Bytes2Hex(got[address]) != hash[2:] {
		t.Errorf("got the code hash %x, want %v", got[address], hash)
	}
}
