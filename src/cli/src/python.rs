//! Python 扩展模块入口（maturin 构建产物 `qtcloud_devops_cli._native`）。
//!
//! Git 子模块（`scan_repo`）能力已于 v0.12.0-alpha.5 下线，暂留空模块占位。

use pyo3::prelude::*;

#[pymodule]
fn _native(_py: Python<'_>, _m: &Bound<'_, PyModule>) -> PyResult<()> {
    Ok(())
}
