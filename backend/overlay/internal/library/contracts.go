package library

// Exact read-only query contracts reviewed with the host's ACL and parameters.
// No unchecked statement from a publisher can reach the database.
var approvedReads = map[string]string{
	"activity/collections": "fb218fc2c5be370a1abce9f3b0eff02acefda38a16fe4c0633c9288bf5c490a1",
	"activity/events":      "0cbb5f33607745537bd1c4672556d9320ab4140f253011c4cf70de86ceef3c3e",
	"api/posts":            "b5d382298e9d602c7319c148dbfd67b06cd02cf217dbd3355594feb591f52ef5",
	"comments/approved":    "151b706220c121028685cc2801ea6567eb9f7e5d2e4edb7c5c4c6fd952abec27",
	"comments/moderation":  "141792061c805b1b2a9fb7f00032ab2be93e159a60912a66b52ac22741163342",
	"gallery/pictures":     "c14d2cb0da156b118f61fa04e3343f449fefeb6ab1d4a0f1aab4bb6be9f9f838",
	"memberships/offers":   "6235ef4265a59bbe37a2a835d32a10ba3aa3af77e6c69cd093d059535353911a",
	"polls/results":        "8503c5bfd520a4a813069c65521a9c98f6a3a9aa19b5ae04a5378c112012617a",
	"reactions/picker":     "f2a01a4092a5829409455851025927c7152131d5e3125a54eed2283003628d9a",
	"related/articles":     "a8cb7bd6400bcd195f6e0f15174d267abecc25a0097c1179349bcd6e76b848bd",
	"related/topics":       "a920922ba43ad31dc93661ee6f37f8d0e53fce6f00513fefd985390dc29802de",
	"resources/catalog":    "7c9f4cdcdc6a45787b38a87e4a5a42babf4469627fc46f6c74dea3984e1182d9",
	"resources/releases":   "1dda560bc483f91dddf64b5a3d8d6841746c1800573fbd9e9216a331bb4aee04",
	"resources/reviews":    "90653ef715d00b092404143bc5c635e6c1e7d12875272f7c075e0b8de609f553",
}
