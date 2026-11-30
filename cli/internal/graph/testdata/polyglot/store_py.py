from . import sibling
from .models import Item, SameName
from . import relative_helper


class Store:
    kind = "store"

    def __init__(self):
        self.count = 0
        self.name = "s"

    def save(self, item: Item) -> Item:
        self.count += 1
        return persist(item)


def persist(item: Item) -> Item:
    return item


def SameName():
    return "py"


@store_app.get("/items/{id}")
def get_item(id: int) -> Item:
    return Item(id)
