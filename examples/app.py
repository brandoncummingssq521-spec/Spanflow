"""Sample input for spanflow code. No imports or side effects."""


def normalize(name):
    return name.strip().casefold()


class Reader:
    @staticmethod
    async def fetch(name):
        return normalize(name)
