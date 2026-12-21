//go:build unittest
// +build unittest

package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/cryptohub-digital/blockbook/bchain"
	"github.com/cryptohub-digital/blockbook/bchain/coins/xcb"
)

func readTestJSON(t *testing.T, path string, v interface{}) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}

// newCoreNode answers like a node whose chain ends with two recorded blocks: the first has the payment
// to a deposit address of the PayTo contract, the second the two payouts from it
func newCoreNode(t *testing.T) *httptest.Server {
	var blocks []map[string]interface{}
	readTestJSON(t, "bchain/coins/xcb/testdata/payto_blocks.json", &blocks)
	var txs map[string]map[string]interface{}
	readTestJSON(t, "bchain/coins/xcb/testdata/payto.json", &txs)

	getBlock := func(id string, withTxs bool) interface{} {
		for i, b := range blocks {
			if id != b["hash"] && id != b["number"] && !(id == "latest" && i == len(blocks)-1) {
				continue
			}
			if withTxs {
				return b
			}
			r := make(map[string]interface{})
			for k, v := range b {
				r[k] = v
			}
			var txids []interface{}
			for _, tx := range b["transactions"].([]interface{}) {
				txids = append(txids, tx.(map[string]interface{})["hash"])
			}
			r["transactions"] = txids
			return r
		}
		return nil
	}

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.NotFound(w, r) // the list of known tokens is empty
			return
		}
		var q struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params []interface{}   `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
			return
		}
		var result interface{}
		switch q.Method {
		case "net_version":
			result = "1"
		case "web3_clientVersion":
			result = "test"
		case "xcb_getBlockByHash", "xcb_getBlockByNumber":
			result = getBlock(q.Params[0].(string), q.Params[1].(bool))
		case "xcb_getTransactionByHash":
			result = txs[q.Params[0].(string)]["tx"]
		case "xcb_getTransactionReceipt":
			result = txs[q.Params[0].(string)]["receipt"]
		case "xcb_getLogs":
			result = []interface{}{}
		case "xcb_getBalance", "xcb_getTransactionCount":
			result = "0x0"
		default:
			t.Errorf("unexpected request to the node: %v", q.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "id": q.ID, "result": result})
	}))
}

// newCoreChain connects to the node with the shipped configuration of the mainnet
func newCoreChain(t *testing.T, nodeURL string) bchain.BlockChain {
	var coin struct {
		Blockbook struct {
			BlockChain struct {
				AdditionalParams map[string]interface{} `json:"additional_params"`
			} `json:"block_chain"`
		} `json:"blockbook"`
	}
	readTestJSON(t, "configs/coins/corecoin.json", &coin)
	config := coin.Blockbook.BlockChain.AdditionalParams
	config["rpc_url"] = nodeURL
	config["rpc_timeout"] = 25
	config["tokens_registry_url"] = nodeURL
	b, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := xcb.NewCoreblockchainRPC(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := chain.Initialize(); err != nil {
		t.Fatal(err)
	}
	return chain
}

func Test_PublicServer_CoreCoinType(t *testing.T) {
	const (
		contract = "cb52e9eb6abda6829899e7c9461ab751f7d5cc477ac0"
		deposit  = "cb36a3d345c69e63fbb8581566b36f87b1553626fce8"
		payment  = "0x7157ac075071e47bc918028423ea188f2e651673dc4a798ab5bce7e68b70d789"
		payout   = "0x76747e26d3b339b4e4b90aad7c93dd89d55f9a674d0915ecd36205dd6b863946"
	)
	// what a list shows for an internal transfer from the deposit address
	transfer := func(to, amount string) string {
		return `<div class="row subhead">Internal Transactions</div><div class="row body">` +
			`<div class="col-md-4"><div class="row tx-addr"><div class="col-12 ellipsis"><a href="/address/` + deposit + `"><span class="copyable">` + deposit + `</span></a></div></div></div>` +
			`<div class="col-md-1 col-xs-12 text-center">&nbsp;<span class="octicon"></span></div>` +
			`<div class="col-md-4"><div class="row tx-addr"><div class="col-12 ellipsis"><a href="/address/` + to + `"><span class="copyable">` + to + `</span></a></div></div></div>` +
			`<div class="col-md-3 amt-out"><span class="amt tx-out copyable" cc="` + amount + ` FAKE">`
	}
	payoutTransfer := transfer("cb408212e7cf4d5d2b7c83d95550437ed1b37c32b239", "68.92775574")
	feeTransfer := transfer("cb662192d2b9f9db5770574a8513e54170ba69ea3683", "2.13178626")
	payoutJSON := `"value":"0","fees":"467422000000000","corecoinSpecific":{"status":1,"nonce":216,"energyLimit":567762,"energyUsed":467422,"energyPrice":"1000000000","data":"0xcab4898d9d82b54e0a6829282bf0388825a7ff052d077faa38575829315e62f4e1a49e1c00000000000000000000cb408212e7cf4d5d2b7c83d95550437ed1b37c32b239000000000000000000000000000000000000000000000003bc9094a68f979800","Error":"",` +
		`"internalTransfers":[{"type":0,"from":"cb36a3d345c69e63fbb8581566b36f87b1553626fce8","to":"cb408212e7cf4d5d2b7c83d95550437ed1b37c32b239","value":"68927755740000000000"}]}`

	node := newCoreNode(t)
	defer node.Close()
	// the chain sets the names of the token types for the whole program
	defer func(m []bchain.TokenTypeName) { bchain.TokenTypeMap = m }(bchain.TokenTypeMap)
	chain := newCoreChain(t, node.URL)

	timeNow = fixedTimeNow
	s, dbpath := setupPublicHTTPServer(chain.GetChainParser(), chain, t, false)
	defer closeAndDestroyPublicServer(t, s, dbpath)
	s.ConnectFullPublicInterface()
	ts := httptest.NewServer(s.https.Handler)
	defer ts.Close()

	tests := []struct {
		name    string
		path    string
		want    []string
		notWant []string
	}{
		{
			name: "explorerTx payout",
			path: "/tx/" + payout,
			want: []string{
				`<td>Value</td><td><span class="amt copyable" cc="0 FAKE">`,
				`<td>Sent by the contract</td><td><span class="amt copyable" cc="68.92775574 FAKE">`,
				payoutTransfer,
			},
		},
		{
			name:    "explorerTx payment",
			path:    "/tx/" + payment,
			want:    []string{`<td>Value</td><td><span class="amt copyable" cc="71.059542 FAKE">`},
			notWant: []string{"Sent by the contract", "Internal Transactions"},
		},
		{
			name: "explorerBlock",
			path: "/block/20159020",
			want: []string{payoutTransfer, feeTransfer},
		},
		{
			name:    "explorerAddress contract",
			path:    "/address/" + contract,
			want:    []string{payoutTransfer, feeTransfer},
			notWant: []string{"<td>Internal Transactions</td>"},
		},
		{
			name: "apiTx payout",
			path: "/api/v2/tx/" + payout,
			want: []string{payoutJSON},
		},
		{
			name:    "apiTx payment",
			path:    "/api/v2/tx/" + payment,
			want:    []string{`"value":"71059542000000000000"`},
			notWant: []string{"internalTransfers"},
		},
		{
			name: "apiAddress contract",
			path: "/api/v2/address/" + contract + "?details=txs",
			want: []string{payoutJSON, `"value":"2131786260000000000"}]`},
		},
		{
			name: "apiBlock",
			path: "/api/v2/block/20159020",
			want: []string{payoutJSON, `"value":"2131786260000000000"}]`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := http.Get(ts.URL + tt.path)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			b, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK {
				t.Errorf("StatusCode = %v, want %v", resp.StatusCode, http.StatusOK)
			}
			for _, c := range tt.want {
				if !strings.Contains(string(b), c) {
					t.Errorf("got\n%s\nwant to contain %v", b, c)
				}
			}
			for _, c := range tt.notWant {
				if strings.Contains(string(b), c) {
					t.Errorf("got\n%s\nwant not to contain %v", b, c)
				}
			}
		})
	}
}
