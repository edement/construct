import numpy as np


def run(inputs, params):
    a = np.asarray(inputs["left"], dtype=float)
    b = np.asarray(inputs["right"], dtype=float)
    if a.shape != b.shape:
        raise ValueError("Входы должны содержать одинаковое число измерений")
    return {"values": (a + b) / 2}
