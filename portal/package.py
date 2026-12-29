"""Build the offline installer and a standalone, non-networked phone demonstration."""
import hashlib
from pathlib import Path
import zipfile

from deploy import HERE, bundle

OUT = HERE / "dist"
PROJECT = HERE.parent
KIT = "UFI003-Portal"
MOCK = """
const DEMO={preview:true,busy:false,message:"",token:"demo",networks:[
 {SSID:"Home Studio",Signal:96},{SSID:"客厅 WiFi",Signal:83},
 {SSID:"Garden_2.4G",Signal:54},{SSID:"Loft",Signal:31}
]};
async function fetch(){return {ok:true,json:async()=>DEMO}}
"""


def preview():
    web = HERE / "web"
    html = (web / "index.html").read_text("utf8")
    css = (web / "style.css").read_text("utf8")
    app = (web / "app.js").read_text("utf8")
    html = html.replace('<link rel="stylesheet" href="/style.css">',
                        '<meta http-equiv="Content-Security-Policy" content="default-src \'none\'; style-src \'unsafe-inline\'; script-src \'unsafe-inline\'; connect-src \'none\'; form-action \'none\'"><style>' + css + '</style>')
    html = html.replace('<script defer src="/app.js"></script>', "")
    html = html.replace("</body>", "<script>" + MOCK + app + "</script></body>")
    return html.replace("请输入路由器密码", "演示请使用虚构密码").encode()


def main():
    OUT.mkdir(exist_ok=True)
    bundle()
    content = {n: (HERE / n).read_bytes() for n in [
        "ufi003-portal.service", "manage.sh", "deploy.py", "Install-Windows.cmd"]}
    content["ufi003-portal"] = (OUT / "ufi003-portal").read_bytes()
    content["preview.html"] = preview()
    (OUT / "preview.html").write_bytes(content["preview.html"])
    doc = (PROJECT / "docs" / "05-portal.md").read_text("utf8")
    content["README.md"] = doc.replace("[总目录](../README.md) · [原有电脑配网工具](03-network.md)",
                                     "[公开仓库](https://github.com/kzeng/ufi003)").replace(
        "(07-panel.md)", "(https://github.com/kzeng/ufi003/blob/main/docs/07-panel.md)").encode()
    pin = PROJECT / "UFI003-WiFi" / "known_hosts"
    if pin.is_file():
        content["known_hosts"] = pin.read_bytes()
    content["SHA256SUMS.txt"] = "".join(
        hashlib.sha256(b).hexdigest() + "  " + name + "\n" for name, b in sorted(content.items())).encode()
    archive = OUT / (KIT + ".zip")
    with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as z:
        for name, b in content.items():
            z.writestr(KIT + "/" + name, b)
    with zipfile.ZipFile(archive) as z:
        assert z.testzip() is None
        for name, b in content.items():
            assert z.read(KIT + "/" + name) == b
    print(archive, len(content), "files; includes local SSH pin:", pin.is_file())
    print("SHA256", hashlib.sha256(archive.read_bytes()).hexdigest())


if __name__ == "__main__":
    main()
