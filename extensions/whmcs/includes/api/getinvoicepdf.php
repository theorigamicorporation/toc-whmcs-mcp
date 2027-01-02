<?php
/**
 * GetInvoicePdf: a custom WHMCS Admin API action for toc-whmcs-mcp.
 *
 * Returns one invoice as a PDF, rendered the same way the admin area's
 * "Download PDF" button does, base64 encoded in the JSON response.
 *
 * Install: copy this file to <whmcs root>/includes/api/getinvoicepdf.php.
 * WHMCS then accepts action=GetInvoicePdf from any API credential whose role
 * may call it (admin roles list custom actions under "API Permissions"; grant
 * this one only to the role the MCP server uses).
 *
 * Request:  invoiceid (int, required)
 * Response: result, pdf (base64), filename
 */

if (!defined('WHMCS')) {
    die('This file cannot be accessed directly');
}

use WHMCS\Database\Capsule;

require_once ROOTDIR . '/includes/invoicefunctions.php';

$invoiceId = (int) ($_REQUEST['invoiceid'] ?? 0);
if ($invoiceId < 1) {
    $apiresults = ['result' => 'error', 'message' => 'invoiceid is required'];
    return;
}

$row = Capsule::table('tblinvoices')->where('id', $invoiceId)->first(['id', 'invoicenum']);
if (!$row) {
    $apiresults = ['result' => 'error', 'message' => 'Invoice ID Not Found'];
    return;
}

$invoice = new WHMCS\Invoice($invoiceId);
$invoice->pdfCreate(Lang::trans('invoicenumber') . ($row->invoicenum ?: $row->id));
$invoice->pdfInvoicePage($invoiceId);
$pdf = $invoice->pdfOutput();

if (!is_string($pdf) || strncmp($pdf, '%PDF-', 5) !== 0) {
    $apiresults = ['result' => 'error', 'message' => 'The invoice could not be rendered as a PDF'];
    return;
}

$apiresults = [
    'result'   => 'success',
    'filename' => 'Invoice-' . ($row->invoicenum ?: $row->id) . '.pdf',
    'pdf'      => base64_encode($pdf),
];
