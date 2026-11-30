use crate::store_rs::{Counter, SameName};
use super::sibling::sibling_fn;

pub struct Store {
    pub count: i32,
}

pub trait Persist {
    fn persist(&self) -> String;
}

impl Persist for Store {
    fn persist(&self) -> String {
        self.count.to_string()
    }
}

impl Store {
    pub fn new() -> Self {
        Store { count: 0 }
    }

    pub fn save(&self) {
        let c = Counter::new();
        c.greet();
    }
}

pub fn top() {
    let s = Store::new();
    s.persist();
    check!();
    SameName();
}

pub fn SameName() {}
