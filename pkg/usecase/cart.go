package usecase

import (
	"context"

	"github.com/nikhilnarayanan623/ecommerce-gin-clean-arch/pkg/api/handler/request"
	"github.com/nikhilnarayanan623/ecommerce-gin-clean-arch/pkg/api/handler/response"
	"github.com/nikhilnarayanan623/ecommerce-gin-clean-arch/pkg/domain"
	"github.com/nikhilnarayanan623/ecommerce-gin-clean-arch/pkg/repository/interfaces"
	service "github.com/nikhilnarayanan623/ecommerce-gin-clean-arch/pkg/usecase/interfaces"
	"github.com/nikhilnarayanan623/ecommerce-gin-clean-arch/pkg/utils"
)

type cartUseCase struct {
	cartRepo    interfaces.CartRepository
	productRepo interfaces.ProductRepository
}

func NewCartUseCase(cartRepo interfaces.CartRepository, productRepo interfaces.ProductRepository) service.CartUseCase {
	return &cartUseCase{
		cartRepo:    cartRepo,
		productRepo: productRepo,
	}
}

func (c *cartUseCase) getCartByUserID(ctx context.Context, userID uint) (domain.Cart, error) {
	cart, err := c.cartRepo.FindCartByUserID(ctx, userID)
	if err != nil {
		return domain.Cart{}, utils.PrependMessageToError(err, "failed to find user cart")
	}
	return cart, nil
}

func (c *cartUseCase) getCartItem(ctx context.Context, cartID, productItemID uint) (domain.CartItem, error) {
	cartItem, err := c.cartRepo.FindCartItemByCartAndProductItemID(ctx, cartID, productItemID)
	if err != nil {
		return domain.CartItem{}, err
	}
	return cartItem, nil
}

func (c *cartUseCase) validateCartItemCount(count, qtyInStock uint) error {
	const maxCartItemQty = 100
	if count < 1 {
		return ErrRequireMinimumCartItemQty
	}
	if count > qtyInStock || count > maxCartItemQty {
		return ErrInvalidCartItemUpdateQty
	}
	return nil
}

// get user cart(it include total price and cartId)
func (c *cartUseCase) GetUserCart(ctx context.Context, userID uint) (cart domain.Cart, err error) {

	cart, err = c.cartRepo.FindCartByUserID(ctx, userID)
	if err != nil {
		return domain.Cart{}, utils.PrependMessageToError(err, "failed to get user cart")
	}

	return cart, nil
}

func (c *cartUseCase) SaveProductItemToCart(ctx context.Context, userID, productItemId uint) error {

	productItem, err := c.productRepo.FindProductItemByID(ctx, productItemId)
	if err != nil {
		return utils.PrependMessageToError(err, "failed to find product items")
	}

	if productItem.QtyInStock == 0 {
		return ErrProductItemOutOfStock
	}

	cart, err := c.getCartByUserID(ctx, userID)
	if err != nil {
		return err
	}
	if cart.ID == 0 {
		cart.ID, err = c.cartRepo.SaveCart(ctx, userID)
		if err != nil {
			return err
		}
	}

	cartItem, err := c.getCartItem(ctx, cart.ID, productItemId)
	if err != nil {
		return err
	}
	if cartItem.ID != 0 {
		return ErrCartItemAlreadyExist
	}

	err = c.cartRepo.SaveCartItem(ctx, cart.ID, productItemId)
	if err != nil {
		return utils.PrependMessageToError(err, "failed to save product items as cart item")
	}

	return nil
}

func (c *cartUseCase) RemoveProductItemFromCartItem(ctx context.Context, userID, productItemId uint) error {

	cart, err := c.getCartByUserID(ctx, userID)
	if err != nil {
		return err
	}
	if cart.ID == 0 {
		return ErrEmptyCart
	}

	cartItem, err := c.getCartItem(ctx, cart.ID, productItemId)
	if err != nil {
		return err
	}
	if cartItem.ID == 0 {
		return ErrCartItemNotExit
	}

	err = c.cartRepo.DeleteCartItem(ctx, cartItem.ID)
	if err != nil {
		return utils.PrependMessageToError(err, "failed to remove product item from cart")
	}

	return nil
}

func (c *cartUseCase) UpdateCartItem(ctx context.Context, updateDetails request.UpdateCartItem) error {

	productItem, err := c.productRepo.FindProductItemByID(ctx, updateDetails.ProductItemID)
	if err != nil {
		return utils.PrependMessageToError(err, "failed to find product items")
	}

	if err := c.validateCartItemCount(updateDetails.Count, productItem.QtyInStock); err != nil {
		return err
	}

	cart, err := c.getCartByUserID(ctx, updateDetails.UserID)
	if err != nil {
		return err
	}
	if cart.ID == 0 {
		return ErrEmptyCart
	}

	cartItem, err := c.getCartItem(ctx, cart.ID, updateDetails.ProductItemID)
	if err != nil {
		return err
	}
	if cartItem.ID == 0 {
		return ErrCartItemNotExit
	}

	if err := c.cartRepo.UpdateCartItemQty(ctx, cartItem.ID, updateDetails.Count); err != nil {
		return utils.PrependMessageToError(err, "failed to update cart item qty")
	}

	return nil
}

func (c *cartUseCase) GetUserCartItems(ctx context.Context, cartId uint) (cartItems []response.CartItem, err error) {
	cartItems, err = c.cartRepo.FindAllCartItemsByCartID(ctx, cartId)
	if err != nil {
		return cartItems, utils.PrependMessageToError(err, "failed to find all cart items")
	}

	return cartItems, nil
}
