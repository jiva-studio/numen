"""Creates model.onnx beside this file: a sentence encoder whose vectors are read from a table.

The ids are those of tokenizer.json. "heron" and "wetland" share a direction and every other token has another one, so
a text with one of the two words is near a text with the other and far from the rest.

Run it with the package onnx installed: python create.py
"""

from pathlib import Path

import onnx
from onnx import TensorProto, helper

PLAIN = [0.0, 0.1, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0]
BIRD = [10.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0]
TABLE = [PLAIN, PLAIN, PLAIN, PLAIN, BIRD, BIRD]

shape = ["batch", "sequence"]
graph = helper.make_graph(
    [helper.make_node("Gather", ["table", "input_ids"], ["last_hidden_state"])],
    "words",
    [
        helper.make_tensor_value_info("input_ids", TensorProto.INT64, shape),
        helper.make_tensor_value_info("attention_mask", TensorProto.INT64, shape),
    ],
    [helper.make_tensor_value_info("last_hidden_state", TensorProto.FLOAT, [*shape, len(PLAIN)])],
    [helper.make_tensor("table", TensorProto.FLOAT, [len(TABLE), len(PLAIN)], sum(TABLE, []))],
)
model = helper.make_model(graph, opset_imports=[helper.make_opsetid("", 13)], ir_version=8)
onnx.checker.check_model(model)
onnx.save(model, Path(__file__).with_name("model.onnx"))
