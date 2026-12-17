from euci import EUci
from nethsec import reverse_proxy


def _setup_db(tmp_path):
    tmp_path.joinpath("nginx").write_text("config location loc1\n\toption location '/app/'\n")
    return EUci(confdir=tmp_path.as_posix())


def _committed_options(u, tmp_path):
    u.commit("nginx")
    return [
        line.split()[1]
        for line in tmp_path.joinpath("nginx").read_text().splitlines()
        if line.strip()[:4] in ("opti", "list")
    ]


def test_set_proxy_pass_ip(tmp_path):
    u = _setup_db(tmp_path)
    reverse_proxy.set_proxy_pass(u, "loc1", "http://192.168.1.1/sub/")
    assert u.get("nginx", "loc1", "proxy_pass") == "http://192.168.1.1/sub/"
    assert u.get("nginx", "loc1", "rewrite", default=None) is None


def test_set_proxy_pass_upstream_without_path(tmp_path):
    u = _setup_db(tmp_path)
    reverse_proxy.set_proxy_pass(u, "loc1", "http://192.168.1.1:8080")
    assert u.get("nginx", "loc1", "proxy_pass") == "http://$upstream"
    assert u.get("nginx", "loc1", "set", list=True) == ("$upstream 192.168.1.1:8080",)
    assert u.get("nginx", "loc1", "rewrite", default=None) is None


def test_set_proxy_pass_upstream_with_path(tmp_path):
    u = _setup_db(tmp_path)
    reverse_proxy.set_proxy_pass(u, "loc1", "https://example.org/sub/")
    assert u.get("nginx", "loc1", "proxy_pass") == "https://$upstream"
    assert u.get("nginx", "loc1", "rewrite") == "^/app/(.*)$ /sub/$1 break"
    # edit again: rewrite must stay after set
    reverse_proxy.set_proxy_pass(u, "loc1", "https://example.org/other/")
    options = _committed_options(u, tmp_path)
    assert options.index("set") < options.index("rewrite")
    assert u.get("nginx", "loc1", "rewrite") == "^/app/(.*)$ /other/$1 break"
    # switching to an IP drops the rewrite
    reverse_proxy.set_proxy_pass(u, "loc1", "http://192.168.1.1/")
    assert u.get("nginx", "loc1", "rewrite", default=None) is None
