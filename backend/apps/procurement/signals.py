"""Where procurement tells the rest of the system that something happened, so notifications can be sent.

notify.py connects them to the university notifications app (notify_system).

Both signals are sent after the transaction commits, so a receiver never sees work that was rolled back.
"""

from django.dispatch import Signal

# A delivery against a purchase order was received into stock.
# Arguments: order, receipt (PurchaseReceipt), requesters (the users whose purchase requests became this order).
goods_received = Signal()

# A purchase request was approved or rejected. Arguments: purchase_request (its state says which).
request_reviewed = Signal()
