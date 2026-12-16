"""Source-of-truth pins for verified Java desktop inputs."""

V86 = {
    'libv86.js': '512855811e6888bc85dbd3d7a3b0b54f28232d9eb0ec7252bd9f01cc60691d04',
    'v86.wasm': '89743e8a7cceb91f8a702b0bd84b975711e7feacff7803f577cde3cb4087502a',
    'seabios.bin': '73e3f359102e3a9982c35fce98eb7cd08f18303ac7f1ba6ebfbe6cdc1c244d98',
    'vgabios.bin': 'a4bc0d80cc3ca028c73dafa8fee396b8d054ce87ebd8abfbd31b06b437607880',
}
KERNEL = 'e44a37f8ba1dcd92faa809469d5fa1ffff7093684380af450c696f2333d37056'
TINYCORE_ISO = '778fc3788d9df3de72970827968b2b195aca827401db6f6f9cbdb737d4300bda'
XCALC_DEB_SIZE = 680_492
XCALC_DEB_SHA256 = 'f80dd35d29fb196e67dca247dfc6d4675510cddc3b2a8b0fff62be1b192671ce'

# Local, opt-in GTK3 witness. Its guest independently admits only this pin.
SWT_PROBE = 'swt-probe.jar'
SWT_PROBE_SHA256 = '4a442d0f0643c7f41146623aa535b74c3e049ed3b18ea27eb2044205fe258f5e'
SWT_PROFILE = 'swt-gtk3-profile.sha256'
