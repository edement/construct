import contextlib
import json
import sys
from pathlib import Path


def json_convert(value):
    tolist = getattr(value, "tolist", None)
    if callable(tolist):
        return tolist()
    raise TypeError(f"Недопустимый тип результата: {type(value).__name__}")


request_path, result_path = map(Path, sys.argv[1:])
with request_path.open(encoding="utf-8") as file:
    request = json.load(file)

namespace = {"__name__": "instrument_block"}
with contextlib.redirect_stdout(sys.stderr):
    exec(compile(request["code"], "<python-block>", "exec"), namespace)
    operation = namespace.get("run")
    if not callable(operation):
        raise ValueError("Добавьте функцию run(inputs, params)")
    result = operation(request["inputs"], request["params"])

if not isinstance(result, dict):
    raise TypeError("run должна вернуть словарь с именами выходов")
if set(result) != set(request["outputs"]):
    raise ValueError("Ключи результата должны совпадать с объявленными выходами")

with result_path.open("w", encoding="utf-8") as file:
    json.dump(result, file, default=json_convert, allow_nan=False)
