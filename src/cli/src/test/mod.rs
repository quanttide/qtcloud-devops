pub(crate) mod audit;
pub(crate) mod coverage;
pub(crate) mod run;
pub(crate) mod status;
pub(crate) mod summary;

pub use crate::stage::test::{is_io_fn, AuditReport, Coverage, TestSummary};
pub use audit::audit;
pub use run::run;
pub use status::{status, status_to};
pub use summary::clear_cache;

#[cfg(test)]
mod tests;
