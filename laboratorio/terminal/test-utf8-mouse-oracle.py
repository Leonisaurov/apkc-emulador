"""Feed actual terminal input bytes into Prompt Toolkit's VT100 parser and mouse binding.

The renderer adapter above the library is only a 240 x 80 logical handler table.
No app or terminal process is started, and all input comes from stdin fixture bytes.
"""
import json
import sys
from types import SimpleNamespace

from prompt_toolkit.input.vt100_parser import Vt100Parser
from prompt_toolkit.key_binding.bindings.mouse import load_mouse_bindings
from prompt_toolkit.keys import Keys
from prompt_toolkit.layout.mouse_handlers import MouseHandlers

want = json.loads(sys.argv[1])
received = []
handlers = MouseHandlers()
handlers.set_mouse_handler_for_range(
    0, 240, 0, 80,
    lambda event: received.append(
        [event.position.x, event.position.y, event.event_type.name, event.button.name]
    ),
)
renderer = SimpleNamespace(
    height_is_known=True, rows_above_layout=0, mouse_handlers=handlers
)
app = SimpleNamespace(renderer=renderer)
binding = load_mouse_bindings().get_bindings_for_keys((Keys.Vt100MouseEvent,))[0]
packets = []
parser = Vt100Parser(packets.append)
parser.feed(sys.stdin.buffer.read().decode("utf-8", "strict"))
parser.flush()
assert len(packets) == len(want), packets
for packet in packets:
    assert packet.key == Keys.Vt100MouseEvent, packet
    binding.handler(SimpleNamespace(data=packet.data, app=app))
assert received == want, (received, want)
